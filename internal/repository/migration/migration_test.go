package migration

import (
	"errors"
	"log/slog"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"gorm.io/gorm"
)

func TestMarkAllAsAppliedRecordsBaseline(t *testing.T) {
	db := openTestDatabase(t)
	if err := MarkAllAsApplied(db); err != nil {
		t.Fatalf("MarkAllAsApplied: %v", err)
	}
	if err := MarkAllAsApplied(db); err != nil {
		t.Fatalf("MarkAllAsApplied twice: %v", err)
	}
	if got := appliedVersions(t, db); !reflect.DeepEqual(got, []string{baselineVersion}) {
		t.Fatalf("applied versions = %v", got)
	}
	if err := Run(db); err != nil {
		t.Fatalf("Run on a fresh baseline: %v", err)
	}
}

func TestRunAdoptsBaselineAfterEveryPreBaselineMigration(t *testing.T) {
	db := openTestDatabase(t)
	logs := captureMigrationLogs(t, slog.LevelInfo)
	if err := createSchemaMigrationsTable(db); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO schema_migrations (version, applied_at) VALUES (?, CURRENT_TIMESTAMP)", lastPreBaselineVersion).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Run(db); err != nil {
			t.Fatalf("Run: %v", err)
		}
	}
	if got := appliedVersions(t, db); !reflect.DeepEqual(got, []string{lastPreBaselineVersion, baselineVersion}) {
		t.Fatalf("applied versions = %v", got)
	}
	if strings.Count(logs.String(), "schema baseline adopted") != 1 {
		t.Fatalf("expected the baseline to be adopted once, logs:\n%s", logs.String())
	}
}

func TestRunRefusesDatabaseThatPredatesBaseline(t *testing.T) {
	for name, ledger := range map[string][]string{
		"no ledger":      nil,
		"partial ledger": {"20260907_add_usage_accounting_fields"},
		"empty ledger":   {},
	} {
		t.Run(name, func(t *testing.T) {
			db := openTestDatabase(t)
			if ledger != nil {
				if err := createSchemaMigrationsTable(db); err != nil {
					t.Fatal(err)
				}
				for _, version := range ledger {
					if err := db.Exec("INSERT INTO schema_migrations (version, applied_at) VALUES (?, CURRENT_TIMESTAMP)", version).Error; err != nil {
						t.Fatal(err)
					}
				}
			}
			err := Run(db)
			if !errors.Is(err, ErrPredatesBaseline) || !strings.Contains(err.Error(), lastPreBaselineVersion) {
				t.Fatalf("expected ErrPredatesBaseline naming %s, got %v", lastPreBaselineVersion, err)
			}
			if got := appliedVersions(t, db); reflect.DeepEqual(got, []string{baselineVersion}) {
				t.Fatalf("refused database must not record the baseline, got %v", got)
			}
		})
	}
}

func TestRunSchemaMigrationAppliesOnceAndRecordsVersion(t *testing.T) {
	db := openTestDatabase(t)
	if err := createSchemaMigrationsTable(db); err != nil {
		t.Fatal(err)
	}
	runs := 0
	migration := databaseMigration{version: "29990101_test", run: func(tx *gorm.DB) error {
		runs++
		return tx.Exec("CREATE TABLE migrated (id INTEGER PRIMARY KEY)").Error
	}}
	for range 2 {
		if err := runSchemaMigration(db, migration); err != nil {
			t.Fatalf("runSchemaMigration: %v", err)
		}
	}
	if runs != 1 || !db.Migrator().HasTable("migrated") {
		t.Fatalf("expected one applied run, got runs=%d", runs)
	}
	if got := appliedVersions(t, db); !reflect.DeepEqual(got, []string{"29990101_test"}) {
		t.Fatalf("applied versions = %v", got)
	}
}

func TestRunSchemaMigrationRollsBackAndLogsErrors(t *testing.T) {
	db := openTestDatabase(t)
	logs := captureMigrationLogs(t, slog.LevelError)
	if err := createSchemaMigrationsTable(db); err != nil {
		t.Fatal(err)
	}
	migration := databaseMigration{version: "29990101_failing", run: func(tx *gorm.DB) error {
		if err := tx.Exec("CREATE TABLE partial (id INTEGER PRIMARY KEY)").Error; err != nil {
			return err
		}
		return errors.New("boom")
	}}
	err := runSchemaMigration(db, migration)
	if err == nil || !strings.Contains(err.Error(), "run schema migration 29990101_failing: boom") {
		t.Fatalf("expected wrapped migration error, got %v", err)
	}
	if db.Migrator().HasTable("partial") || len(appliedVersions(t, db)) != 0 {
		t.Fatal("expected the failed migration to roll back")
	}
	if !strings.Contains(logs.String(), `msg="schema migration failed"`) || !strings.Contains(logs.String(), "version=29990101_failing") {
		t.Fatalf("expected an error log, got:\n%s", logs.String())
	}
}

// TestMigrationsApplyToEveryExistingShape runs the baseline adoption and every
// post-baseline migration against both schema shapes an existing deployment
// can have: one created fresh from the entities and one upgraded through the
// squashed migrations.
func TestMigrationsApplyToEveryExistingShape(t *testing.T) {
	for name, fixture := range map[string]string{
		"fresh":    filepath.Join("..", "testdata", "fresh_schema.sql"),
		"upgraded": filepath.Join("testdata", "upgraded_schema.sql"),
	} {
		t.Run(name, func(t *testing.T) {
			db := openShapeDatabase(t, fixture)
			for range 2 {
				if err := Run(db); err != nil {
					t.Fatalf("Run: %v", err)
				}
			}
			want := []string{lastPreBaselineVersion, baselineVersion}
			for _, migration := range orderedMigrations() {
				want = append(want, migration.version)
			}
			sort.Strings(want)
			if got := appliedVersions(t, db); !reflect.DeepEqual(got, want) {
				t.Fatalf("applied versions = %v, want %v", got, want)
			}
		})
	}
}
