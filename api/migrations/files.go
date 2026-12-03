package migrations

import "embed"

// Files contains the migration SQL and the PostgreSQL role bootstrap.
//
//go:embed *.up.sql bootstrap/10-create-roles.sh
var Files embed.FS
