package domain

import (
	"context"
	"time"
)

// SchemaVersion is the singleton record of the schema version currently
// deployed to the database. It is the single source of truth for the upgrade
// path check: the migration tasks refuse to run migrations for a database
// stamped by an incompatible version.
type SchemaVersion struct {
	// Version is the raw build version (git describe output), kept verbatim so
	// operators can see exactly which build last migrated the database.
	Version string `json:"version"`
	// Schema is the normalized semver used for comparisons. Empty when the
	// build version could not be parsed (e.g. "dev").
	Schema string `json:"schema,omitempty"`
	// MigratedAt is when the record was last written.
	MigratedAt time.Time `json:"migratedAt"`
}

// SchemaVersionRepository persists the singleton schema version record.
type SchemaVersionRepository interface {
	// Get returns the recorded version; ok is false when no record exists (a
	// fresh install or an installation from before version tracking).
	Get(ctx context.Context) (*SchemaVersion, bool, error)
	// Save upserts the singleton record.
	Save(ctx context.Context, o *SchemaVersion) error
}
