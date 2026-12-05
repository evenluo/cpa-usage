package migration

import (
	"database/sql"
	"fmt"
	"time"

	"cpa-usage/internal/entities"
	"gorm.io/gorm"
)

// serviceTierPricingTierSQL mirrors repository.pricingTierSQLExpression over
// unqualified usage_events columns. Migrations keep their own copy so a later
// change to the read-side normalizer cannot alter what this migration did.
const serviceTierPricingTierSQL = `(CASE LOWER(COALESCE(
	NULLIF(TRIM(upstream_service_tier, char(32, 9, 10, 11, 12, 13)), ''),
	NULLIF(TRIM(response_service_tier, char(32, 9, 10, 11, 12, 13)), ''),
	NULLIF(TRIM(effective_service_tier, char(32, 9, 10, 11, 12, 13)), ''),
	NULLIF(TRIM(service_tier, char(32, 9, 10, 11, 12, 13)), ''), ''))
	WHEN 'priority' THEN 'priority'
	WHEN 'fast' THEN 'priority'
	WHEN 'flex' THEN 'flex'
	ELSE '' END)`

// addServiceTierPricingMigration adds optional priority/flex rates to model
// prices and the billed pricing tier to the hourly rollup key. Existing rollup
// rows default to the standard tier, which is exact for hours without priority
// or flex attempts; only hours holding those are scheduled for a rebuild.
func addServiceTierPricingMigration(tx *gorm.DB) error {
	if tx.Migrator().HasTable(&entities.ModelPriceSetting{}) {
		for _, column := range []string{
			"priority_prompt_price_per1_m", "priority_completion_price_per1_m", "priority_cache_price_per1_m", "priority_cache_write_price_per1_m",
			"flex_prompt_price_per1_m", "flex_completion_price_per1_m", "flex_cache_price_per1_m", "flex_cache_write_price_per1_m",
		} {
			if tx.Migrator().HasColumn(&entities.ModelPriceSetting{}, column) {
				continue
			}
			if err := tx.Exec("ALTER TABLE model_price_settings ADD COLUMN " + column + " REAL").Error; err != nil {
				return fmt.Errorf("add model_price_settings.%s column: %w", column, err)
			}
		}
	}

	if !tx.Migrator().HasTable(&entities.UsageRollupHourly{}) {
		return nil
	}
	if !tx.Migrator().HasColumn(&entities.UsageRollupHourly{}, "pricing_tier") {
		if err := tx.Exec("ALTER TABLE usage_rollups_hourly ADD COLUMN pricing_tier TEXT NOT NULL DEFAULT ''").Error; err != nil {
			return fmt.Errorf("add usage_rollups_hourly.pricing_tier column: %w", err)
		}
	}
	if err := tx.Exec("DROP INDEX IF EXISTS uniq_usage_rollups_hourly_dimensions").Error; err != nil {
		return fmt.Errorf("drop hourly rollup dimension index: %w", err)
	}
	if err := tx.Exec(`CREATE UNIQUE INDEX uniq_usage_rollups_hourly_dimensions ON usage_rollups_hourly
		(bucket_start, provider, model, auth_type, auth_index, api_key_identity, pricing_tier)`).Error; err != nil {
		return fmt.Errorf("create hourly rollup dimension index: %w", err)
	}

	if !tx.Migrator().HasTable(&entities.UsageRollupBackfillState{}) || !tx.Migrator().HasTable(&entities.UsageEvent{}) {
		return nil
	}
	earliest, latest, found, err := tieredUsageBucketBounds(tx)
	if err != nil || !found {
		return err
	}
	return scheduleUsageRollupBackfillForBuckets(tx, earliest, latest, "service-tier-pricing")
}

func tieredUsageBucketBounds(tx *gorm.DB) (time.Time, time.Time, bool, error) {
	var earliest, latest sql.NullString
	row := tx.Raw(`SELECT
		strftime('%Y-%m-%dT%H:00:00Z', MIN(timestamp)),
		strftime('%Y-%m-%dT%H:00:00Z', MAX(timestamp))
		FROM usage_events
		WHERE ` + serviceTierPricingTierSQL + ` <> ''`).Row()
	if err := row.Scan(&earliest, &latest); err != nil {
		return time.Time{}, time.Time{}, false, fmt.Errorf("load tiered usage bucket bounds: %w", err)
	}
	if !earliest.Valid || !latest.Valid {
		return time.Time{}, time.Time{}, false, nil
	}
	earliestBucket, err := time.Parse(time.RFC3339, earliest.String)
	if err != nil {
		return time.Time{}, time.Time{}, false, fmt.Errorf("parse earliest tiered bucket %q: %w", earliest.String, err)
	}
	latestBucket, err := time.Parse(time.RFC3339, latest.String)
	if err != nil {
		return time.Time{}, time.Time{}, false, fmt.Errorf("parse latest tiered bucket %q: %w", latest.String, err)
	}
	return earliestBucket, latestBucket, true, nil
}
