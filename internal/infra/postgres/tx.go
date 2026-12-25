package postgres

import (
	"context"
	"fmt"
	"hash/fnv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// LockNSSpaceTree isolates advisory locks for space recursive tree topology mutations.
	LockNSSpaceTree int32 = 0x42554401 // 1112884225
	// LockNSAuthSetup serializes first-run owner initialization.
	LockNSAuthSetup int32 = 0x42554402 // 1112884226
)

// TxRunner wraps transaction lifecycle management over a pgxpool.Pool.
type TxRunner struct {
	pool *pgxpool.Pool
}

// NewTxRunner constructs a TxRunner backed by pool.
func NewTxRunner(pool *pgxpool.Pool) *TxRunner {
	return &TxRunner{pool: pool}
}

// Pool exposes the underlying pgxpool.Pool for read queries.
func (r *TxRunner) Pool() *pgxpool.Pool {
	return r.pool
}

// WithTx executes fn inside a single database transaction, rolling back on error or panic.
func (r *TxRunner) WithTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(context.Background())
		}
	}()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	committed = true
	return nil
}

// SpaceTreeLockKey deterministically maps a space ULID to a signed 32-bit advisory lock key.
func SpaceTreeLockKey(spaceID string) int32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(spaceID))
	return int32(h.Sum32())
}

// AcquireSpaceTreeLock acquires the transaction-scoped advisory lock for one space tree.
func AcquireSpaceTreeLock(ctx context.Context, tx pgx.Tx, spaceID string) error {
	key := SpaceTreeLockKey(spaceID)
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1, $2)`, LockNSSpaceTree, key)
	if err != nil {
		return fmt.Errorf("acquire space tree lock: %w", err)
	}
	return nil
}

// AcquireDualSpaceTreeLocks acquires tree locks for two spaces in strictly ascending
// int32 order to mathematically eliminate cross-space move deadlocks.
func AcquireDualSpaceTreeLocks(ctx context.Context, tx pgx.Tx, spaceA, spaceB string) error {
	k1 := SpaceTreeLockKey(spaceA)
	k2 := SpaceTreeLockKey(spaceB)
	if k1 > k2 {
		k1, k2 = k2, k1
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1, $2)`, LockNSSpaceTree, k1); err != nil {
		return fmt.Errorf("acquire first space tree lock: %w", err)
	}
	if k2 != k1 {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1, $2)`, LockNSSpaceTree, k2); err != nil {
			return fmt.Errorf("acquire second space tree lock: %w", err)
		}
	}
	return nil
}

// AcquireAuthSetupLock serializes first-run owner setup requests.
func AcquireAuthSetupLock(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1, $2)`, LockNSAuthSetup, int32(1))
	if err != nil {
		return fmt.Errorf("acquire auth setup lock: %w", err)
	}
	return nil
}
