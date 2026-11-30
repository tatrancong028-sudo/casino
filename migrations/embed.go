package migrations

import "embed"

// FS holds golang-migrate SQL files.
//
//go:embed *.sql
var FS embed.FS
