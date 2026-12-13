// Package migration evolves existing SQLite databases from the 2026-12 schema
// baseline forward.
//
// A fresh database is created from the current entities (AutoMigrate) and
// marked as being at the latest version, so a migration only ever runs on a
// database that was already on disk. The migrations written before the
// baseline were squashed in 2026-12; their history lives in git. A database
// that never reached the baseline is refused with a message instead of being
// half-migrated.
//
// To change the schema, change the entity and append a migration to
// orderedMigrations that brings an existing database to the same shape. If
// the change alters how rollups are built, the migration also schedules a
// rollup rebuild through the usage rollup backfill state.
package migration

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"
)

const (
	// baselineVersion marks a database at the 2026-12 schema baseline.
	baselineVersion = "20261205_baseline"
	// lastPreBaselineVersion is the newest migration squashed into the
	// baseline. A database whose ledger holds it has every pre-baseline
	// migration applied and is adopted onto the baseline.
	lastPreBaselineVersion = "20261205_add_service_tier_pricing"
)

// ErrPredatesBaseline means the database is older than the schema baseline.
var ErrPredatesBaseline = errors.New("database predates the 2026-12 schema baseline")

type databaseMigration struct {
	version string
	run     func(*gorm.DB) error
}

// orderedMigrations lists the migrations after the baseline, oldest first.
func orderedMigrations() []databaseMigration {
	return []databaseMigration{
		{version: "20261213_add_usage_event_failure_code", run: addUsageEventFailureCode},
	}
}

// addUsageEventFailureCode adds CPA's fail.code. Existing attempts keep NULL:
// their codes were never stored and cannot be recovered.
func addUsageEventFailureCode(tx *gorm.DB) error {
	if tx.Migrator().HasColumn("usage_events", "failure_code") {
		return nil
	}
	return tx.Exec("ALTER TABLE usage_events ADD COLUMN failure_code TEXT").Error
}

func Run(db *gorm.DB) error {
	if err := createSchemaMigrationsTable(db); err != nil {
		return err
	}
	if err := adoptBaseline(db); err != nil {
		return err
	}
	for _, migration := range orderedMigrations() {
		if err := runSchemaMigration(db, migration); err != nil {
			return err
		}
	}
	return nil
}

func MarkAllAsApplied(db *gorm.DB) error {
	if err := createSchemaMigrationsTable(db); err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		versions := []string{baselineVersion}
		for _, migration := range orderedMigrations() {
			versions = append(versions, migration.version)
		}
		for _, version := range versions {
			if err := tx.Exec("INSERT OR IGNORE INTO schema_migrations (version, applied_at) VALUES (?, ?)", version, now).Error; err != nil {
				return fmt.Errorf("mark schema migration %s applied: %w", version, err)
			}
		}
		return nil
	})
}

// adoptBaseline records the baseline for a database that applied every
// pre-baseline migration, and refuses one that did not.
func adoptBaseline(db *gorm.DB) error {
	atBaseline, err := hasVersion(db, baselineVersion)
	if err != nil || atBaseline {
		return err
	}
	complete, err := hasVersion(db, lastPreBaselineVersion)
	if err != nil {
		return err
	}
	if !complete {
		return fmt.Errorf("%w: it lacks schema migration %s; start a CPA Usage image built from commit 382b9d1 (PR #197) through 703975a once to finish the old migrations, then upgrade", ErrPredatesBaseline, lastPreBaselineVersion)
	}
	if err := db.Exec("INSERT OR IGNORE INTO schema_migrations (version, applied_at) VALUES (?, ?)", baselineVersion, time.Now().UTC()).Error; err != nil {
		return fmt.Errorf("record schema baseline: %w", err)
	}
	slog.Info("schema baseline adopted", "version", baselineVersion)
	return nil
}

func hasVersion(db *gorm.DB, version string) (bool, error) {
	var count int64
	if err := db.Table("schema_migrations").Where("version = ?", version).Count(&count).Error; err != nil {
		return false, fmt.Errorf("check schema migration %s: %w", version, err)
	}
	return count > 0, nil
}

func createSchemaMigrationsTable(db *gorm.DB) error {
	if err := db.Exec("CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at DATETIME NOT NULL)").Error; err != nil {
		return fmt.Errorf("create schema_migrations table: %w", err)
	}
	return nil
}

func runSchemaMigration(db *gorm.DB, migration databaseMigration) error {
	return db.Transaction(func(tx *gorm.DB) error {
		applied, err := hasVersion(tx, migration.version)
		if err != nil {
			slog.Error("schema migration failed", "version", migration.version, "error", err)
			return err
		}
		if applied {
			return nil
		}
		slog.Info("schema migration started", "version", migration.version)
		if err := migration.run(tx); err != nil {
			slog.Error("schema migration failed", "version", migration.version, "error", err)
			return fmt.Errorf("run schema migration %s: %w", migration.version, err)
		}
		if err := tx.Exec("INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)", migration.version, time.Now().UTC()).Error; err != nil {
			slog.Error("schema migration failed", "version", migration.version, "error", err)
			return fmt.Errorf("record schema migration %s: %w", migration.version, err)
		}
		slog.Info("schema migration applied", "version", migration.version)
		return nil
	})
}
