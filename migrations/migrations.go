// Package migrations embeds the SQL migrations of the application database.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS
