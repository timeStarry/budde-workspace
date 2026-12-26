package syncsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/klauspost/compress/zstd"

	"github.com/timeStarry/budde-workspace/internal/config"
	"github.com/timeStarry/budde-workspace/internal/domain/node"
	"github.com/timeStarry/budde-workspace/internal/domain/search"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
	"github.com/timeStarry/budde-workspace/internal/infra/storage"
)

// RestoreOptions configures VerifySnapshot or ApplySnapshot.
type RestoreOptions struct {
	Driver                   storage.SyncTargetDriver
	ManifestKey              string
	AgeIdentityFile          string
	AgeIdentities            []age.Identity
	CurrentSchemaVersion     int64
	TargetDatabaseURL        string
	BlobStore                *blobstore.LocalStore
	MasterKeyFile            string
	ResetEncryptedCreds      bool
}

// VerifySnapshot downloads and cryptographically verifies a full snapshot (schema version, SHA-256, decryption).
func VerifySnapshot(ctx context.Context, opts RestoreOptions) (SnapshotManifest, LogicalDumpPayload, error) {
	if opts.Driver == nil {
		return SnapshotManifest{}, LogicalDumpPayload{}, errors.New("storage driver is required")
	}
	manKey := strings.TrimSpace(opts.ManifestKey)
	if manKey == "" {
		latestRaw, err := opts.Driver.Get(ctx, "snapshots/latest.json")
		if err != nil {
			return SnapshotManifest{}, LogicalDumpPayload{}, fmt.Errorf("read snapshots/latest.json: %w", err)
		}
		var ptr struct {
			ManifestKey string `json:"manifest_key"`
		}
		if err := json.Unmarshal(latestRaw, &ptr); err != nil || ptr.ManifestKey == "" {
			return SnapshotManifest{}, LogicalDumpPayload{}, errors.New("invalid latest.json pointer")
		}
		manKey = ptr.ManifestKey
	}

	manRaw, err := opts.Driver.Get(ctx, manKey)
	if err != nil {
		return SnapshotManifest{}, LogicalDumpPayload{}, fmt.Errorf("read manifest %s: %w", manKey, err)
	}
	var man SnapshotManifest
	if err := json.Unmarshal(manRaw, &man); err != nil {
		return SnapshotManifest{}, LogicalDumpPayload{}, fmt.Errorf("parse manifest: %w", err)
	}
	if opts.CurrentSchemaVersion > 0 && man.SchemaMigrationVersion > opts.CurrentSchemaVersion {
		return man, LogicalDumpPayload{}, fmt.Errorf("snapshot schema version %d exceeds supported version %d; upgrade binary first",
			man.SchemaMigrationVersion, opts.CurrentSchemaVersion)
	}

	dumpEnc, err := opts.Driver.Get(ctx, man.DBDumpKey)
	if err != nil {
		return man, LogicalDumpPayload{}, fmt.Errorf("read db dump %s: %w", man.DBDumpKey, err)
	}
	if got := sha256Hex(dumpEnc); got != man.DBDumpSHA256 {
		return man, LogicalDumpPayload{}, fmt.Errorf("db dump SHA-256 mismatch: got %s want %s", got, man.DBDumpSHA256)
	}

	compressed := dumpEnc
	if man.EncryptionMode == "age" {
		ids, err := loadAgeIdentities(opts)
		if err != nil {
			return man, LogicalDumpPayload{}, err
		}
		compressed, err = decryptAge(dumpEnc, ids)
		if err != nil {
			return man, LogicalDumpPayload{}, fmt.Errorf("age decrypt db dump: %w", err)
		}
	}

	dec, err := zstd.NewReader(nil)
	if err != nil {
		return man, LogicalDumpPayload{}, err
	}
	defer dec.Close()
	rawDump, err := dec.DecodeAll(compressed, nil)
	if err != nil {
		return man, LogicalDumpPayload{}, fmt.Errorf("zstd decompress db dump: %w", err)
	}

	var payload LogicalDumpPayload
	if err := json.Unmarshal(rawDump, &payload); err != nil {
		return man, LogicalDumpPayload{}, fmt.Errorf("parse logical dump: %w", err)
	}

	// Verify every manifest asset exists, decrypts (if age), and matches SHA-256.
	if len(man.Assets) > 0 {
		var ids []age.Identity
		if man.EncryptionMode == "age" {
			ids, err = loadAgeIdentities(opts)
			if err != nil {
				return man, LogicalDumpPayload{}, err
			}
		}
		for _, a := range man.Assets {
			raw, gErr := opts.Driver.Get(ctx, a.Key)
			if gErr != nil {
				return man, LogicalDumpPayload{}, fmt.Errorf("verify snapshot asset %s: %w", a.Key, gErr)
			}
			plain := raw
			if man.EncryptionMode == "age" {
				plain, err = decryptAge(raw, ids)
				if err != nil {
					return man, LogicalDumpPayload{}, fmt.Errorf("decrypt snapshot asset %s: %w", a.Key, err)
				}
			}
			if got := sha256Hex(plain); got != a.SHA256 {
				return man, LogicalDumpPayload{}, fmt.Errorf("snapshot asset SHA-256 mismatch for %s: got %s", a.Key, got)
			}
		}
	}
	return man, payload, nil
}

// ApplySnapshot restores a verified snapshot into a clean migrated PostgreSQL database.
// Enforces XOR between MasterKeyFile and ResetEncryptedCreds.
func ApplySnapshot(ctx context.Context, opts RestoreOptions) (SnapshotManifest, error) {
	hasKey := strings.TrimSpace(opts.MasterKeyFile) != ""
	if hasKey == opts.ResetEncryptedCreds {
		return SnapshotManifest{}, errors.New("specify exactly one of --master-key-file or --reset-encrypted-credentials")
	}
	man, dump, err := VerifySnapshot(ctx, opts)
	if err != nil {
		return man, err
	}
	// If restoring with a master key file, verify it can decrypt existing encrypted envelopes BEFORE writing blobs/DB.
	if hasKey {
		keys, kErr := security.LoadKeyRing(config.ProfileB, "", opts.MasterKeyFile)
		if kErr != nil {
			return man, fmt.Errorf("load master-key-file: %w", kErr)
		}
		for _, rowRaw := range dump.Tables["storage_endpoints"] {
			var se struct {
				ID                    string `json:"id"`
				DriverConfigEncrypted string `json:"driver_config_encrypted"`
			}
			if json.Unmarshal(rowRaw, &se) == nil && strings.HasPrefix(se.DriverConfigEncrypted, "\\x") {
				var rawHex []byte
				if _, sErr := fmt.Sscanf(se.DriverConfigEncrypted[2:], "%x", &rawHex); sErr == nil && len(rawHex) > 1 {
					if _, dErr := keys.DecryptEnvelope("storage_endpoints", se.ID, "driver_config_encrypted", rawHex); dErr != nil {
						return man, fmt.Errorf("master-key-file failed decrypting storage_endpoints.%s: %w", se.ID, dErr)
					}
				}
			}
		}
		for _, rowRaw := range dump.Tables["sync_targets"] {
			var st struct {
				ID                    string `json:"id"`
				DriverConfigEncrypted string `json:"driver_config_encrypted"`
			}
			if json.Unmarshal(rowRaw, &st) == nil && strings.HasPrefix(st.DriverConfigEncrypted, "\\x") {
				var rawHex []byte
				if _, sErr := fmt.Sscanf(st.DriverConfigEncrypted[2:], "%x", &rawHex); sErr == nil && len(rawHex) > 1 {
					if _, dErr := keys.DecryptEnvelope("sync_targets", st.ID, "driver_config_encrypted", rawHex); dErr != nil {
						return man, fmt.Errorf("master-key-file failed decrypting sync_targets.%s: %w", st.ID, dErr)
					}
				}
			}
		}
		for _, rowRaw := range dump.Tables["publish_targets"] {
			var pt struct {
				ID               string  `json:"id"`
				SigningSecretEnc *string `json:"signing_secret_enc"`
				BearerTokenEnc   *string `json:"bearer_token_enc"`
			}
			if json.Unmarshal(rowRaw, &pt) == nil {
				if pt.SigningSecretEnc != nil && strings.HasPrefix(*pt.SigningSecretEnc, "\\x") {
					var rawHex []byte
					if _, sErr := fmt.Sscanf((*pt.SigningSecretEnc)[2:], "%x", &rawHex); sErr == nil && len(rawHex) > 1 {
						if _, dErr := keys.DecryptEnvelope("publish_targets", pt.ID, "signing_secret_enc", rawHex); dErr != nil {
							return man, fmt.Errorf("master-key-file failed decrypting publish_targets.%s.signing_secret_enc: %w", pt.ID, dErr)
						}
					}
				}
				if pt.BearerTokenEnc != nil && strings.HasPrefix(*pt.BearerTokenEnc, "\\x") {
					var rawHex []byte
					if _, sErr := fmt.Sscanf((*pt.BearerTokenEnc)[2:], "%x", &rawHex); sErr == nil && len(rawHex) > 1 {
						if _, dErr := keys.DecryptEnvelope("publish_targets", pt.ID, "bearer_token_enc", rawHex); dErr != nil {
							return man, fmt.Errorf("master-key-file failed decrypting publish_targets.%s.bearer_token_enc: %w", pt.ID, dErr)
						}
					}
				}
			}
		}
		for _, rowRaw := range dump.Tables["workspace_secrets"] {
			var ws struct {
				ID             string `json:"id"`
				ValueEncrypted string `json:"value_encrypted"`
			}
			if json.Unmarshal(rowRaw, &ws) == nil && strings.HasPrefix(ws.ValueEncrypted, "\\x") {
				var rawHex []byte
				if _, sErr := fmt.Sscanf(ws.ValueEncrypted[2:], "%x", &rawHex); sErr == nil && len(rawHex) > 1 {
					if _, dErr := keys.DecryptEnvelope("workspace_secrets", ws.ID, "value_encrypted", rawHex); dErr != nil {
						return man, fmt.Errorf("master-key-file failed decrypting workspace_secrets.%s.value_encrypted: %w", ws.ID, dErr)
					}
				}
			}
		}
	}
	if err := postgres.MigrateUp(ctx, opts.TargetDatabaseURL); err != nil {
		return man, fmt.Errorf("migrate target db: %w", err)
	}
	pool, err := postgres.NewPool(ctx, opts.TargetDatabaseURL)
	if err != nil {
		return man, err
	}
	defer pool.Close()

	// Verify and restore CAS blobs first if BlobStore provided.
	if opts.BlobStore != nil && len(man.Assets) > 0 {
		var ids []age.Identity
		if man.EncryptionMode == "age" {
			ids, err = loadAgeIdentities(opts)
			if err != nil {
				return man, err
			}
		}
		for _, a := range man.Assets {
			raw, gErr := opts.Driver.Get(ctx, a.Key)
			if gErr != nil {
				return man, fmt.Errorf("missing snapshot asset %s: %w", a.Key, gErr)
			}
			plain := raw
			if man.EncryptionMode == "age" {
				plain, err = decryptAge(raw, ids)
				if err != nil {
					return man, fmt.Errorf("decrypt asset %s: %w", a.Key, err)
				}
			}
			if got := sha256Hex(plain); got != a.SHA256 {
				return man, fmt.Errorf("asset SHA-256 mismatch for %s", a.SHA256)
			}
			// Also find matching storage_key from media_blobs rows.
			for _, rowRaw := range dump.Tables["media_blobs"] {
				var mb struct {
					SHA256     string `json:"sha256"`
					StorageKey string `json:"storage_key"`
				}
				if json.Unmarshal(rowRaw, &mb) == nil && mb.SHA256 == a.SHA256 && mb.StorageKey != "" {
					if !strings.HasPrefix(mb.StorageKey, "blobs/") || strings.Contains(mb.StorageKey, "..") || strings.ContainsRune(mb.StorageKey, 0) {
						return man, fmt.Errorf("invalid storage_key in snapshot media_blobs: %q", mb.StorageKey)
					}
					if wErr := opts.BlobStore.Put(ctx, mb.StorageKey, plain); wErr != nil {
						return man, wErr
					}
				}
			}
		}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return man, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Truncate destination tables in reverse dependency order before importing snapshot.
	var truncList []string
	for i := len(snapshotTables) - 1; i >= 0; i-- {
		truncList = append(truncList, snapshotTables[i])
	}
	if _, err := tx.Exec(ctx, "TRUNCATE TABLE "+strings.Join(truncList, ", ")+" CASCADE"); err != nil {
		return man, fmt.Errorf("truncate target db: %w", err)
	}
	if _, err := tx.Exec(ctx, "SET CONSTRAINTS ALL DEFERRED"); err != nil {
		return man, err
	}

	for _, tbl := range snapshotTables {
		rows := dump.Tables[tbl]
		if len(rows) == 0 {
			continue
		}
		for _, r := range rows {
			// Skip encrypted credentials if resetting.
			if opts.ResetEncryptedCreds {
				if tbl == "storage_endpoints" {
					var m map[string]any
					if json.Unmarshal(r, &m) == nil {
						m["driver_config_encrypted"] = `\x00`
						r, _ = json.Marshal(m)
					}
				} else if tbl == "sync_targets" {
					var m map[string]any
					if json.Unmarshal(r, &m) == nil {
						m["enabled"] = false
						m["status"] = "paused"
						m["driver_config_encrypted"] = `\x00`
						r, _ = json.Marshal(m)
					}
				} else if tbl == "publish_targets" {
					var m map[string]any
					if json.Unmarshal(r, &m) == nil {
						m["is_enabled"] = false
						m["signing_secret_enc"] = nil
						m["bearer_token_enc"] = nil
						r, _ = json.Marshal(m)
					}
				} else if tbl == "workspace_secrets" {
					var m map[string]any
					if json.Unmarshal(r, &m) == nil {
						m["value_encrypted"] = `\x00`
						m["agent_policy_json"] = map[string]any{
							"allow_agent_use":  false,
							"allowed_hosts":    []string{},
							"allowed_slots":    []string{"header"},
							"require_approval": false,
						}
						r, _ = json.Marshal(m)
					}
				}
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s SELECT * FROM json_populate_record(NULL::%s, $1::json)`, tbl, tbl), string(r)); err != nil {
				return man, fmt.Errorf("restore table %s: %w", tbl, err)
			}
		}
	}
	// Rebuild node_search_index from restored nodes using the pure-Go CJK Unigram+Bigram tokenizer
	// so both Chinese and Latin full-text search work immediately after disaster recovery.
	type restoredNodeRow struct {
		id, spaceID, nodeKind, title, encryptionMode string
		contentMD                                    *string
		currentRev                                   int
		deletedAt                                    *time.Time
		updatedAt                                    time.Time
	}
	nRows, err := tx.Query(ctx, `
		SELECT id, space_id, node_kind, title, encryption_mode, content_md, current_revision, deleted_at, updated_at
		FROM nodes
	`)
	if err != nil {
		return man, fmt.Errorf("query restored nodes for search index: %w", err)
	}
	var restoredNodes []restoredNodeRow
	for nRows.Next() {
		var nr restoredNodeRow
		if err := nRows.Scan(&nr.id, &nr.spaceID, &nr.nodeKind, &nr.title, &nr.encryptionMode, &nr.contentMD, &nr.currentRev, &nr.deletedAt, &nr.updatedAt); err != nil {
			nRows.Close()
			return man, fmt.Errorf("scan restored node for search index: %w", err)
		}
		restoredNodes = append(restoredNodes, nr)
	}
	if err := nRows.Err(); err != nil {
		nRows.Close()
		return man, fmt.Errorf("iterate restored nodes for search index: %w", err)
	}
	nRows.Close()

	for _, nr := range restoredNodes {
		plainText := ""
		excerpt := ""
		if nr.encryptionMode != "none" {
			excerpt = "[端到端加密文档]"
		} else if nr.nodeKind == "markdown" && nr.contentMD != nil {
			analysis := node.AnalyzeMarkdown(*nr.contentMD)
			plainText = analysis.PlainText
			excerpt = analysis.PlainExcerpt
		}
		tokTitle := search.Tokenize(nr.title)
		tokBody := search.Tokenize(plainText)
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_search_index (node_id, space_id, node_kind, title_trgm, plain_excerpt, tsv_document, indexed_rev, deleted_at, updated_at)
			VALUES (
				$1, $2, $3, $4, $5,
				setweight(to_tsvector('simple', $6), 'A') || setweight(to_tsvector('simple', $7), 'B'),
				$8, $9, $10
			)
			ON CONFLICT (node_id) DO UPDATE SET
				space_id = EXCLUDED.space_id,
				node_kind = EXCLUDED.node_kind,
				title_trgm = EXCLUDED.title_trgm,
				plain_excerpt = EXCLUDED.plain_excerpt,
				tsv_document = EXCLUDED.tsv_document,
				indexed_rev = EXCLUDED.indexed_rev,
				deleted_at = EXCLUDED.deleted_at,
				updated_at = EXCLUDED.updated_at
		`, nr.id, nr.spaceID, nr.nodeKind, nr.title, excerpt, tokTitle, tokBody, nr.currentRev, nr.deletedAt, nr.updatedAt); err != nil {
			return man, fmt.Errorf("rebuild node_search_index for %s: %w", nr.id, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return man, fmt.Errorf("commit restore: %w", err)
	}
	return man, nil
}

func loadAgeIdentities(opts RestoreOptions) ([]age.Identity, error) {
	if len(opts.AgeIdentities) > 0 {
		return opts.AgeIdentities, nil
	}
	if strings.TrimSpace(opts.AgeIdentityFile) == "" {
		return nil, errors.New("age identity file is required to decrypt age-encrypted snapshot")
	}
	f, err := os.Open(opts.AgeIdentityFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return age.ParseIdentities(f)
}
