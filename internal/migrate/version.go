package migrate

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/gitsang/aigw/internal/domain"
	"github.com/gitsang/aigw/internal/version"
)

// MigrationFloor is the oldest recorded schema version this binary can migrate
// from directly.
//
// This implements the GitLab-style upgrade path: only the migrations of the
// current and the previous minor/major release are kept in the tree, so an
// installation that skipped a release cannot be migrated in one hop — it must
// first be upgraded to the release that still ships the skipped migrations.
//
// An empty value disables the check until the first release tag exists.
// Bump this whenever migration tasks are deleted.
const MigrationFloor = ""

// recordVersionTask writes the current build version after every other task has
// succeeded, so a database is only ever stamped with a version that has been
// fully migrated. It must stay last in the task list.
var recordVersionTask = Task{
	Name: "record_version",
	Once: false, // rewritten on every startup so the stored version tracks upgrades
	Run:  runRecordVersion,
}

func runRecordVersion(ctx context.Context, i *Migrator) error {
	store := i.repositories.SchemaVersion()
	if store == nil {
		return fmt.Errorf("schema version repository is required")
	}

	raw := version.Version
	schema := normalizeVersion(raw)

	// Never downgrade the recorded schema to empty. A development build
	// ("dev") has no comparable version, and overwriting a valid schema with an
	// empty one would permanently disable the upgrade path check for every
	// later release. Keep the known schema and only refresh the raw build stamp.
	if schema == "" {
		existing, ok, err := store.Get(ctx)
		if err != nil {
			return err
		}
		if ok && existing.Schema != "" {
			schema = existing.Schema
		}
	}

	rec := &domain.SchemaVersion{
		Version:    raw,
		Schema:     schema,
		MigratedAt: time.Now(),
	}
	if err := store.Save(ctx, rec); err != nil {
		return fmt.Errorf("record schema version %q failed: %w", raw, err)
	}
	i.logger.Info("recorded schema version",
		slog.String("version", raw), slog.String("schema", rec.Schema))
	return nil
}

// checkUpgradePath enforces the supported upgrade path before any migration
// runs: a database stamped with a version older than MigrationFloor cannot be
// migrated by this binary and must be upgraded through the intermediate release
// first.
//
// Missing version records (fresh install or an installation from before
// version tracking existed) are allowed and only logged, because there is no
// evidence of an unsupported jump; the record is written at the end of the run.
func checkUpgradePath(ctx context.Context, store domain.SchemaVersionRepository, logger *slog.Logger) error {
	rec, ok, err := store.Get(ctx)
	if err != nil {
		return err
	}

	if !ok {
		logger.Warn("no recorded schema version; treating as fresh or pre-versioning installation",
			slog.String("currentVersion", version.Version))
		return nil
	}

	err = evaluateUpgradePath(rec.Version, rec.Schema, version.Version, MigrationFloor)
	if err != nil {
		return err
	}

	logger.Info("upgrade path check passed",
		slog.String("databaseVersion", rec.Version),
		slog.String("currentVersion", version.Version),
		slog.String("schemaFloor", MigrationFloor))
	return nil
}

// evaluateUpgradePath is the pure decision behind checkUpgradePath. It returns
// an error when moving from the recorded version to the current version is not
// supported, and nil when it is (including when either version cannot be
// parsed, which disables the check rather than blocking startup).
func evaluateUpgradePath(recordedRaw, recordedSchema, currentRaw, floorRaw string) error {
	dbVersion := recordedSchema
	current := normalizeVersion(currentRaw)
	floor := normalizeVersion(floorRaw)

	if dbVersion == "" {
		// The previous build had an unparseable version; nothing to compare.
		return nil
	}
	if current == "" || floor == "" {
		return nil
	}

	// Downgrade: the database was migrated by a newer build. Running older
	// migration code against a newer schema is unsupported.
	if semver.Compare(dbVersion, current) > 0 {
		return fmt.Errorf(
			"database schema %s is newer than this binary %s: downgrade is not supported, "+
				"deploy version %s or later",
			dbVersion, current, dbVersion)
	}

	// Too old: the migrations needed to reach this binary were already removed.
	//
	// The operator must first land on a release that still ships those
	// migrations (floor), let it run, and only then move to this build. When this
	// binary *is* that release (current == floor) there is no second hop, so the
	// message must not tell them to upgrade to where they already are.
	if semver.Compare(dbVersion, floor) < 0 {
		if semver.Compare(floor, current) < 0 {
			return fmt.Errorf(
				"database schema %s is older than the oldest version this release can migrate from (%s): "+
					"upgrade to %s first to run the required migrations, then upgrade to %s",
				dbVersion, floor, floor, current)
		}
		return fmt.Errorf(
			"database schema %s is older than the oldest version this release can migrate from (%s): "+
				"upgrade to %s first to run the required migrations",
			dbVersion, floor, floor)
	}

	return nil
}

// normalizeVersion turns a build version into a comparable semver string.
//
// The build version comes from `git describe --tags --always --match "v*"`, so
// it can be a plain tag (v0.6.0), a tag with commit distance and hash
// (v0.6.0-10-gcc39438), a bare commit hash (cc39438), a dirty tag
// (v0.6.0-dirty) or the "dev" fallback. The commit distance must be dropped:
// semver would otherwise read "10-gcc39438" as a prerelease, which sorts
// *below* v0.6.0 even though that build is newer.
//
// Returns "" when no semver can be derived.
func normalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	v = strings.TrimSuffix(v, "-dirty")

	// Strip the "<commits>-g<hash>" suffix produced by git describe.
	if i := strings.LastIndex(v, "-g"); i > 0 {
		if j := strings.LastIndex(v[:i], "-"); j > 0 && isNumeric(v[j+1:i]) {
			v = v[:j]
		}
	}

	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	if !semver.IsValid(v) {
		return ""
	}
	return semver.Canonical(v)
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
