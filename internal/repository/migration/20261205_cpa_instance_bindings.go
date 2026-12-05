package migration

import (
	"fmt"

	"cpa-usage/internal/entities"
	"gorm.io/gorm"
)

// createCPAInstanceBindingsMigration adds an empty binding table. Existing
// databases bind to the first CPA server ID observed after upgrade; history
// recorded before that is not attributed retroactively.
func createCPAInstanceBindingsMigration(tx *gorm.DB) error {
	if tx.Migrator().HasTable(&entities.CPAInstanceBinding{}) {
		return nil
	}
	if err := tx.Exec(`CREATE TABLE cpa_instance_bindings (
		id INTEGER PRIMARY KEY,
		server_id TEXT NOT NULL,
		bound_at DATETIME NOT NULL
	)`).Error; err != nil {
		return fmt.Errorf("create cpa instance bindings: %w", err)
	}
	return nil
}
