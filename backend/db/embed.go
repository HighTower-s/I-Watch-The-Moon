// Package db exposes the SQL schema so the sqlite adapter applies the same file sqlc reads.
package db

import _ "embed"

//go:embed schema.sql
var Schema string
