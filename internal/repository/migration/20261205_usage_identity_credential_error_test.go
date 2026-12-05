package migration

import (
	"testing"

	"cpa-usage/internal/entities"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAddUsageIdentityCredentialErrorMigrationAddsNullableJSONColumn(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(testSQLiteDSN(t.TempDir()+"/credential-error.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	if err := db.Exec(`CREATE TABLE usage_identities (id integer primary key, identity text)`).Error; err != nil {
		t.Fatalf("create usage identities: %v", err)
	}
	if err := addUsageIdentityCredentialErrorMigration(db); err != nil {
		t.Fatalf("add credential error field: %v", err)
	}
	if err := addUsageIdentityCredentialErrorMigration(db); err != nil {
		t.Fatalf("add credential error field idempotently: %v", err)
	}
	if !db.Migrator().HasColumn(&entities.UsageIdentity{}, "credential_error") {
		t.Fatal("expected usage_identities.credential_error")
	}
	var row struct {
		CredentialError *string
	}
	if err := db.Table("usage_identities").Create(map[string]any{"identity": "existing"}).Scan(&row).Error; err != nil {
		t.Fatalf("insert existing row: %v", err)
	}
	if row.CredentialError != nil {
		t.Fatalf("expected migrated credential error to stay null, got %+v", row)
	}
}
