package migrations

import "embed"

// FS embeds all forward-only SQL migration files for pressly/goose/v3.
//
//go:embed *.sql
var FS embed.FS

// LatestSchemaVersion is the highest migration sequence bundled in this binary.
const LatestSchemaVersion int64 = 11
