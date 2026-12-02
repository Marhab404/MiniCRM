package migrations

import "embed"

// FS holds embedded versioned SQL migration files.
//
//go:embed *.sql
var FS embed.FS
