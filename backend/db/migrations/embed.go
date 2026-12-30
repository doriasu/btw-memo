package migrations

import "embed"

// FS contains the embedded goose SQL migration files.
//
//go:embed *.sql
var FS embed.FS
