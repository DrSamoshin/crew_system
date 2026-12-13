// Package migrations holds the goose SQL migrations, embedded in the binary.
//
// Files are named NNNNN_description.sql; sqlc reads the same files as the schema.
package migrations

import "embed"

// FS holds every file of this directory; goose picks the numbered .sql ones.
//
//go:embed *
var FS embed.FS
