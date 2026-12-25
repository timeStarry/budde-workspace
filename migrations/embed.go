package migrations

import "embed"

// FS embeds all forward-only SQL migration files for pressly/goose/v3.
//
//go:embed *.sql
var FS embed.FS
