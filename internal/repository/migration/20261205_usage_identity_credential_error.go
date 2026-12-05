package migration

import (
	"fmt"

	"cpa-usage/internal/entities"
	"gorm.io/gorm"
)

func addUsageIdentityCredentialErrorMigration(tx *gorm.DB) error {
	if !tx.Migrator().HasTable(&entities.UsageIdentity{}) {
		return nil
	}
	if tx.Migrator().HasColumn(&entities.UsageIdentity{}, "credential_error") {
		return nil
	}
	if err := tx.Exec("ALTER TABLE usage_identities ADD COLUMN credential_error TEXT").Error; err != nil {
		return fmt.Errorf("add usage_identities.credential_error column: %w", err)
	}
	return nil
}
