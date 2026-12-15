package migrate

import (
	"context"
	"embed"
	"fmt"
)

//go:embed sql/*.sql
var sqlFS embed.FS

// baselineSchemaTask creates the whole cumulative schema in its current final
// shape. The script is idempotent: every CREATE/ADD is guarded with IF NOT
// EXISTS and every legacy rename/drop runs only when the old structure is
// present, so the task is a no-op on an already-migrated database and can be
// replayed after its record is deleted.
//
// One logical change is one task: future schema changes add their own
// migrate_*.go task instead of appending to this script.
var baselineSchemaTask = Task{
	Name: "baseline_schema",
	Once: true,
	Run:  runBaselineSchema,
}

func runBaselineSchema(ctx context.Context, i *Migrator) error {
	script, err := sqlFS.ReadFile("sql/baseline_schema.sql")
	if err != nil {
		return fmt.Errorf("read baseline schema sql failed: %w", err)
	}
	if err := i.repositories.Schema().ExecSQL(ctx, string(script)); err != nil {
		return fmt.Errorf("apply baseline schema failed: %w", err)
	}
	return nil
}
