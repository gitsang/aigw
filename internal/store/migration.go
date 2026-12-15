package store

import (
	"context"
	"errors"
	"time"

	"github.com/gitsang/aigw/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// migrationBookkeepingDDL creates the tables the migration framework uses to
// record completed tasks and the schema version. Like the old schema replay it
// is idempotent, so it can run on every start.
const migrationBookkeepingDDL = `
CREATE TABLE IF NOT EXISTS migration_tasks (
    task_id TEXT PRIMARY KEY,
    complete BOOLEAN NOT NULL DEFAULT FALSE,
    version TEXT NOT NULL DEFAULT '',
    completed_time TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS schema_version (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    version TEXT NOT NULL DEFAULT '',
    schema TEXT NOT NULL DEFAULT '',
    migrated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
`

// NewMigrationRepositories ensures the migration bookkeeping tables exist and
// returns the repository set the migrate component reads and writes through.
func NewMigrationRepositories(ctx context.Context, s *Store) (*domain.Repositories, error) {
	if _, err := s.pool.Exec(ctx, migrationBookkeepingDDL, pgx.QueryExecModeSimpleProtocol); err != nil {
		return nil, err
	}
	return &domain.Repositories{
		MigrationTaskRepository: &migrationTaskRepository{pool: s.pool},
		SchemaVersionRepository: &schemaVersionRepository{pool: s.pool},
		SchemaRepository:        &schemaRepository{pool: s.pool},
	}, nil
}

type schemaRepository struct {
	pool *pgxpool.Pool
}

func (r *schemaRepository) ExecSQL(ctx context.Context, script string) error {
	_, err := r.pool.Exec(ctx, script, pgx.QueryExecModeSimpleProtocol)
	return err
}

type migrationTaskRepository struct {
	pool *pgxpool.Pool
}

func (r *migrationTaskRepository) List(ctx context.Context) ([]*domain.MigrationTask, error) {
	rows, err := r.pool.Query(ctx, `
SELECT task_id, complete, version, completed_time
FROM migration_tasks ORDER BY task_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*domain.MigrationTask{}
	for rows.Next() {
		rec := &domain.MigrationTask{}
		if err := rows.Scan(&rec.Task, &rec.Complete, &rec.Version, &rec.CompletedTime); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *migrationTaskRepository) Get(ctx context.Context, task string) (*domain.MigrationTask, bool, error) {
	rec := &domain.MigrationTask{}
	err := r.pool.QueryRow(ctx, `
SELECT task_id, complete, version, completed_time
FROM migration_tasks WHERE task_id = $1`, task).
		Scan(&rec.Task, &rec.Complete, &rec.Version, &rec.CompletedTime)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return rec, true, nil
}

func (r *migrationTaskRepository) Save(ctx context.Context, o *domain.MigrationTask) error {
	_, err := r.pool.Exec(ctx, `
INSERT INTO migration_tasks (task_id, complete, version, completed_time)
VALUES ($1, $2, $3, $4)
ON CONFLICT (task_id) DO UPDATE
SET complete = EXCLUDED.complete,
    version = EXCLUDED.version,
    completed_time = EXCLUDED.completed_time`,
		o.Task, o.Complete, o.Version, o.CompletedTime)
	return err
}

func (r *migrationTaskRepository) Delete(ctx context.Context, task string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM migration_tasks WHERE task_id = $1`, task)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type schemaVersionRepository struct {
	pool *pgxpool.Pool
}

func (r *schemaVersionRepository) Get(ctx context.Context) (*domain.SchemaVersion, bool, error) {
	rec := &domain.SchemaVersion{}
	err := r.pool.QueryRow(ctx, `SELECT version, schema, migrated_at FROM schema_version WHERE id = 1`).
		Scan(&rec.Version, &rec.Schema, &rec.MigratedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return rec, true, nil
}

func (r *schemaVersionRepository) Save(ctx context.Context, o *domain.SchemaVersion) error {
	migratedAt := o.MigratedAt
	if migratedAt.IsZero() {
		migratedAt = time.Now()
	}
	_, err := r.pool.Exec(ctx, `
INSERT INTO schema_version (id, version, schema, migrated_at)
VALUES (1, $1, $2, $3)
ON CONFLICT (id) DO UPDATE
SET version = EXCLUDED.version,
    schema = EXCLUDED.schema,
    migrated_at = EXCLUDED.migrated_at`,
		o.Version, o.Schema, migratedAt)
	return err
}
