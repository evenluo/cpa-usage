package repository

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cpa-usage/internal/config"
)

// TestFreshSchemaMatchesGolden pins the schema a fresh database gets from the
// entities. Existing databases only change through migrations, so an entity
// change that moves this schema needs a migration that brings an existing
// database to the same shape. Regenerate with UPDATE_SCHEMA_GOLDEN=1 after
// adding that migration.
func TestFreshSchemaMatchesGolden(t *testing.T) {
	db, err := OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "fresh.db")})
	if err != nil {
		t.Fatalf("open fresh database: %v", err)
	}
	closeTestDatabase(t, db)

	var statements []string
	if err := db.Raw("SELECT sql FROM sqlite_master WHERE sql IS NOT NULL AND name NOT LIKE 'sqlite_%' ORDER BY type DESC, name").Scan(&statements).Error; err != nil {
		t.Fatalf("read schema: %v", err)
	}
	got := strings.Join(statements, ";\n") + ";\n"
	golden := filepath.Join("testdata", "fresh_schema.sql")
	if os.Getenv("UPDATE_SCHEMA_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read golden schema (run with UPDATE_SCHEMA_GOLDEN=1 to create it): %v", err)
	}
	if got != string(want) {
		t.Fatalf("fresh schema changed. Add a migration for existing databases, then regenerate %s with UPDATE_SCHEMA_GOLDEN=1.\ngot:\n%s", golden, got)
	}
}
