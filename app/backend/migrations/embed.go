// Package migrations embeds the goose SQL migration files so the API binary
// can run `api migrate` without shipping loose files.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
