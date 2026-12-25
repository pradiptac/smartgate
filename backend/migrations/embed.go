// Package migrations embeds the SQL migrations, so that every binary and every
// deployment, SaaS or dedicated, applies exactly the same schema.
package migrations

import "embed"

// FS holds the goose migrations.
//
//go:embed *.sql
var FS embed.FS
