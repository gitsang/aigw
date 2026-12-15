package domain

import "context"

// SchemaRepository executes schema statements against the database. Migration
// tasks read and write through repositories, so a SQL-backed task depends on
// this repository instead of on a database handle.
type SchemaRepository interface {
	// ExecSQL runs a multi-statement SQL script in one round trip. The script
	// must be idempotent: a migration task marked Once can be replayed after
	// its record is deleted.
	ExecSQL(ctx context.Context, script string) error
}
