package migrate

import (
	"context"
	"embed"
	"fmt"
	"log/slog"
	"time"

	"github.com/gitsang/aigw/internal/domain"
	"github.com/gitsang/aigw/internal/lock"
	"github.com/gitsang/aigw/internal/version"
)

type Config struct{}

type Task struct {
	Name string
	Once bool
	Run  func(ctx context.Context, i *Migrator) error
}

const (
	migrateLockKey = "migrate-run"
	migrateLockTTL = 10 * time.Minute
)

// Migrator owns every dependency the migration tasks need. Tasks receive the
// Migrator itself, so they read the dependencies from the same place the
// runner does instead of from a parallel context struct.
type Migrator struct {
	logger       *slog.Logger
	repositories *domain.Repositories
	lock         lock.DistributedLock

	config Config
	tasks  []Task
}

// Option configures a Migrator.
type Option func(*Migrator)

func WithLogHandler(logHandler slog.Handler) Option {
	return func(i *Migrator) {
		if logHandler != nil {
			i.logger = slog.New(logHandler)
		}
	}
}

func WithConfig(config Config) Option {
	return func(i *Migrator) {
		i.config = config
	}
}

// WithRepositories injects the complete repository set. Migration tasks read
// the migration task and schema version collections through it, so no task
// depends on a database handle or on a single collection's repository.
func WithRepositories(repositories *domain.Repositories) Option {
	return func(i *Migrator) {
		i.repositories = repositories
	}
}

func WithLock(l lock.DistributedLock) Option {
	return func(i *Migrator) {
		i.lock = l
	}
}

func New(options ...Option) *Migrator {
	i := &Migrator{
		logger: slog.Default(),
		tasks: []Task{
			// Renames must run before the baseline schema so CREATE TABLE IF
			// NOT EXISTS never shadows a legacy table that still needs renaming.
			migrateRenameRoutingTables,
			migrateRequestLogsAPITypeToAPISchema,
			migrateBaselineSchema,
			// Legacy data migrations: each one migrates one released change.
			migrateVirtualModelToRoutingRules,
			migrateDropRoutingAPITypeColumns,
			migrateRoutingPriorityDefault,
			migrateAPITypesToAPISchema,
			migrateReplacePricingWithCostColumns,
			migrateBackfillProviderSlug,
			migrateAllowXGoogAPIKeyAuth,
			migrateDropHealthProbeSchema,
			migrateDropAppColumns,
			migrateAudioBilling,
			migrateRequestLogTTFTAndIDs,
			migrateCacheReadTokens,
			recordVersionTask, // Must Stay Last
		},
	}
	for _, apply := range options {
		if apply != nil {
			apply(i)
		}
	}
	return i
}

//go:embed sql/*.sql
var sqlFS embed.FS

// sqlFileTask builds the one-time task backed by sql/<name>.sql. Every
// migration task is one file named migrate_*.go whose task name is the file
// name without the .go suffix, and its SQL lives in sql/<name>.sql.
func sqlFileTask(name string) Task {
	return Task{
		Name: name,
		Once: true,
		Run: func(ctx context.Context, i *Migrator) error {
			script, err := sqlFS.ReadFile("sql/" + name + ".sql")
			if err != nil {
				return fmt.Errorf("read %s sql failed: %w", name, err)
			}
			if err := i.repositories.Schema().ExecSQL(ctx, string(script)); err != nil {
				return fmt.Errorf("exec %s sql failed: %w", name, err)
			}
			return nil
		},
	}
}

func (i *Migrator) Migrate(ctx context.Context) error {
	if err := validateRepositories(i.repositories); err != nil {
		return err
	}

	if i.lock != nil {
		release, err := acquireMigrateLock(ctx, i.lock, i.logger)
		if err != nil {
			return err
		}
		defer release()
	} else {
		i.logger.Warn("migrate lock is not configured, tasks will run without distributed lock")
	}

	// Refuse to run migrations when the database was migrated by an incompatible
	// version. This is a hard gate: a partial migration would be worse than a
	// failed startup.
	if err := checkUpgradePath(ctx, i.repositories.SchemaVersion(), i.logger); err != nil {
		return err
	}

	for _, task := range i.tasks {
		if task.Name == "" || task.Run == nil {
			return fmt.Errorf("migrate task name and run are required")
		}

		if task.Once {
			done, err := taskCompleted(ctx, i.repositories.MigrationTask(), task.Name)
			if err != nil {
				return fmt.Errorf("check migrate task %s failed: %w", task.Name, err)
			}
			if done {
				i.logger.Info("skip completed migrate task", slog.String("task", task.Name))
				continue
			}
		}

		i.logger.Info("run migrate task", slog.String("task", task.Name))
		if err := task.Run(ctx, i); err != nil {
			return fmt.Errorf("migrate task %s failed: %w", task.Name, err)
		}

		if task.Once {
			if err := markTaskCompleted(ctx, i.repositories.MigrationTask(), task.Name); err != nil {
				return fmt.Errorf("record migrate task %s completed failed: %w", task.Name, err)
			}
			i.logger.Info("migrate task completed", slog.String("task", task.Name))
		}
	}

	return nil
}

// validateRepositories fails fast on a half-injected repository set. Migration
// tasks write task bookkeeping and the schema version, so a missing collection
// must be reported before any task runs rather than in the middle of a
// migration.
func validateRepositories(repositories *domain.Repositories) error {
	switch {
	case repositories == nil:
		return fmt.Errorf("repositories are required")
	case repositories.MigrationTask() == nil:
		return fmt.Errorf("migrate task repository is required")
	case repositories.SchemaVersion() == nil:
		return fmt.Errorf("schema version repository is required")
	case repositories.Schema() == nil:
		return fmt.Errorf("schema repository is required")
	}
	return nil
}

func taskCompleted(ctx context.Context, store domain.MigrationTaskRepository, name string) (bool, error) {
	rec, ok, err := store.Get(ctx, name)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	return rec.Complete, nil
}

func markTaskCompleted(ctx context.Context, store domain.MigrationTaskRepository, name string) error {
	return store.Save(ctx, &domain.MigrationTask{
		Task:          name,
		Complete:      true,
		Version:       version.Version,
		CompletedTime: time.Now(),
	})
}

func acquireMigrateLock(ctx context.Context, l lock.DistributedLock, logger *slog.Logger) (func(), error) {
	acquired, err := l.Acquire(ctx, migrateLockKey, migrateLockTTL)
	if err != nil {
		return nil, fmt.Errorf("acquire migrate lock failed: %w", err)
	}
	for !acquired {
		logger.Info("migrate lock held by another instance, waiting")
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
		acquired, err = l.Acquire(ctx, migrateLockKey, migrateLockTTL)
		if err != nil {
			return nil, fmt.Errorf("acquire migrate lock failed: %w", err)
		}
	}
	return func() {
		if err := l.Release(context.Background(), migrateLockKey); err != nil {
			logger.Warn("release migrate lock failed", slog.Any("err", err))
		}
	}, nil
}
