package domain

import (
	"context"
	"time"
)

// MigrationTask is the run record of a one-time migration task (schema
// migration, data backfill, repair). It lives in the migration_tasks table and
// is consulted on every start so completed once-tasks are skipped. Deleting a
// record lets the task run again on the next restart.
type MigrationTask struct {
	// Task is the unique identifier of the migration task.
	Task string `json:"task"`
	// Complete reports whether the task has completed.
	Complete bool `json:"complete"`
	// Version is the build version of the service that completed the task. Empty
	// for records written before version tracking was added to the task records.
	Version string `json:"version,omitempty"`
	// CompletedTime is when the task completed.
	CompletedTime time.Time `json:"completedTime,omitempty"`
}

type MigrationTaskRepository interface {
	// List returns every task record ordered by task name.
	List(ctx context.Context) ([]*MigrationTask, error)
	// Get returns the record of task. ok is false when no record exists.
	Get(ctx context.Context, task string) (*MigrationTask, bool, error)
	// Save upserts the record, keyed by task.
	Save(ctx context.Context, o *MigrationTask) error
	Delete(ctx context.Context, task string) error
}
