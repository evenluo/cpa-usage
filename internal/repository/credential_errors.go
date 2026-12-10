package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"cpa-usage/internal/entities"
	"gorm.io/gorm"
)

// RecordUsageIdentityCredentialError stores a CPA errors-channel event on every
// identity whose CPA auth_index matches. An event never replaces a newer one,
// because pub/sub delivery after a reconnect is not ordered with earlier events.
// It returns the number of identities that now hold the event.
func RecordUsageIdentityCredentialError(ctx context.Context, db *gorm.DB, authIndex string, observation entities.CredentialErrorObservation) (int, error) {
	if db == nil {
		return 0, fmt.Errorf("database is nil")
	}
	authIndex = strings.TrimSpace(authIndex)
	if authIndex == "" {
		return 0, fmt.Errorf("credential error auth_index is required")
	}
	encoded, err := json.Marshal(observation)
	if err != nil {
		return 0, fmt.Errorf("encode credential error: %w", err)
	}
	updated := 0
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var identities []entities.UsageIdentity
		if err := tx.Select("id", "credential_error").
			Where("identity = ? AND is_deleted = ?", authIndex, false).
			Find(&identities).Error; err != nil {
			return fmt.Errorf("load identities for credential error: %w", err)
		}
		for _, identity := range identities {
			if identity.CredentialError != nil && identity.CredentialError.OccurredAt.After(observation.OccurredAt) {
				continue
			}
			if err := tx.Model(&entities.UsageIdentity{}).Where("id = ?", identity.ID).
				UpdateColumn("credential_error", string(encoded)).Error; err != nil {
				return fmt.Errorf("update credential error: %w", err)
			}
			updated++
		}
		return nil
	})
	return updated, err
}
