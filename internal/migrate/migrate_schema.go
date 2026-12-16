package migrate

import (
	"context"
	"embed"
	"fmt"
)

//go:embed sql/*.sql
var sqlFS embed.FS

// legacyDataTask migrates data written by earlier releases into the current
// shape: table/column renames, value backfills and drops of retired columns.
// It runs before baseline_schema so a legacy table is renamed into its current
// name instead of being shadowed by a fresh empty one, and is a no-op on a
// fresh database or an already-migrated one.
var legacyDataTask = Task{
	Name: "legacy_data_migrate",
	Once: true,
	Run:  runLegacyDataMigrate,
}

// baselineSchemaTask creates every table in its current final shape. It is DDL
// only and idempotent, so it is a no-op on an existing database and can be
// replayed after its record is deleted.
var baselineSchemaTask = Task{
	Name: "baseline_schema",
	Once: true,
	Run:  runBaselineSchema,
}

func runLegacyDataMigrate(ctx context.Context, i *Migrator) error {
	if err := applySQLFile(ctx, i, "sql/legacy_data_migrate.sql"); err != nil {
		return fmt.Errorf("migrate legacy data failed: %w", err)
	}
	return nil
}

func runBaselineSchema(ctx context.Context, i *Migrator) error {
	if err := applySQLFile(ctx, i, "sql/baseline_schema.sql"); err != nil {
		return fmt.Errorf("apply baseline schema failed: %w", err)
	}
	return nil
}

func applySQLFile(ctx context.Context, i *Migrator, file string) error {
	script, err := sqlFS.ReadFile(file)
	if err != nil {
		return fmt.Errorf("read %s failed: %w", file, err)
	}
	if err := i.repositories.Schema().ExecSQL(ctx, string(script)); err != nil {
		return fmt.Errorf("exec %s failed: %w", file, err)
	}
	return nil
}
