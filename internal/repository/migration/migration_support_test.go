package migration

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openTestDatabase(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "migration.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func appliedVersions(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var versions []string
	if err := db.Table("schema_migrations").Order("version asc").Pluck("version", &versions).Error; err != nil {
		t.Fatalf("load schema migrations: %v", err)
	}
	return versions
}

func captureMigrationLogs(t *testing.T, level slog.Level) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: level})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logs
}

// schemaColumns lists the columns of every table, by table name.
func schemaColumns(t *testing.T, db *gorm.DB) map[string]map[string]bool {
	t.Helper()
	var tables []string
	if err := db.Raw("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'").Scan(&tables).Error; err != nil {
		t.Fatalf("list tables: %v", err)
	}
	columns := map[string]map[string]bool{}
	for _, table := range tables {
		var names []string
		if err := db.Raw("SELECT name FROM pragma_table_info(?)", table).Scan(&names).Error; err != nil {
			t.Fatalf("list %s columns: %v", table, err)
		}
		columns[table] = map[string]bool{}
		for _, name := range names {
			columns[table][name] = true
		}
	}
	return columns
}

// openShapeDatabase loads a schema fixture and records the baseline, giving
// a database as an existing deployment has it.
func openShapeDatabase(t *testing.T, fixture string) *gorm.DB {
	t.Helper()
	raw, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatalf("read schema fixture: %v", err)
	}
	var lines []string
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "--") {
			lines = append(lines, line)
		}
	}
	db := openTestDatabase(t)
	for _, statement := range strings.Split(strings.Join(lines, "\n"), ";\n") {
		if strings.TrimSpace(statement) == "" || strings.Contains(statement, "schema_migrations") {
			continue
		}
		if err := db.Exec(statement).Error; err != nil {
			t.Fatalf("load %s: %v\n%s", fixture, err, statement)
		}
	}
	if !db.Migrator().HasTable("usage_events") || !db.Migrator().HasTable("usage_rollups_hourly") {
		t.Fatalf("%s did not create the expected tables", fixture)
	}
	if err := createSchemaMigrationsTable(db); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO schema_migrations (version, applied_at) VALUES (?, CURRENT_TIMESTAMP)", lastPreBaselineVersion).Error; err != nil {
		t.Fatal(err)
	}
	return db
}
