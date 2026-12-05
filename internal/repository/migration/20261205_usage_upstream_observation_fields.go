package migration

import (
	"database/sql"
	"fmt"
	"time"

	"cpa-usage/internal/entities"
	"gorm.io/gorm"
)

// addUsageUpstreamObservationFieldsMigration adds the CPA v8.1.15 optional
// observations (service tiers, response model, cache-write TTL split and
// upstream-reported cost), the cache-write price columns and the rollup sums
// that let raw and rollup Cost reads price cache writes identically.
func addUsageUpstreamObservationFieldsMigration(tx *gorm.DB) error {
	type column struct {
		name       string
		definition string
	}
	tables := []struct {
		model   any
		table   string
		columns []column
	}{
		{model: &entities.UsageEvent{}, table: "usage_events", columns: []column{
			{name: "effective_service_tier", definition: "TEXT"},
			{name: "upstream_service_tier", definition: "TEXT"},
			{name: "response_model", definition: "TEXT"},
			{name: "cache_write_5m_tokens", definition: "INTEGER"},
			{name: "cache_write_1h_tokens", definition: "INTEGER"},
			{name: "upstream_cost_usd", definition: "REAL"},
			{name: "upstream_cost_is_byok", definition: "NUMERIC"},
			{name: "upstream_inference_cost_usd", definition: "REAL"},
		}},
		{model: &entities.UsageRollupHourly{}, table: "usage_rollups_hourly", columns: []column{
			{name: "canonical_complete_cache_write_tokens", definition: "INTEGER NOT NULL DEFAULT 0"},
			{name: "canonical_complete_cache_write_1h_tokens", definition: "INTEGER NOT NULL DEFAULT 0"},
			{name: "upstream_cost_usd", definition: "REAL NOT NULL DEFAULT 0"},
			{name: "upstream_cost_attempts", definition: "INTEGER NOT NULL DEFAULT 0"},
		}},
		{model: &entities.ModelPriceSetting{}, table: "model_price_settings", columns: []column{
			{name: "cache_write_price_per1_m", definition: "REAL"},
			{name: "cache_write_1h_price_per1_m", definition: "REAL"},
		}},
	}
	for _, table := range tables {
		if !tx.Migrator().HasTable(table.model) {
			continue
		}
		for _, column := range table.columns {
			if tx.Migrator().HasColumn(table.model, column.name) {
				continue
			}
			if err := tx.Exec("ALTER TABLE " + table.table + " ADD COLUMN " + column.name + " " + column.definition).Error; err != nil {
				return fmt.Errorf("add %s.%s column: %w", table.table, column.name, err)
			}
		}
	}

	if !tx.Migrator().HasTable(&entities.UsageRollupHourly{}) ||
		!tx.Migrator().HasTable(&entities.UsageRollupBackfillState{}) ||
		!tx.Migrator().HasTable(&entities.UsageEvent{}) {
		return nil
	}
	// Existing events carry no TTL split or upstream cost, so those zero
	// defaults are exact. Complete cache-write tokens already exist inside the
	// prompt sum, so only hours holding them need the rollup rebuild.
	earliest, latest, found, err := completeCacheWriteBucketBounds(tx)
	if err != nil || !found {
		return err
	}
	return scheduleUsageRollupBackfillForBuckets(tx, earliest, latest, "cache-write")
}

func completeCacheWriteBucketBounds(tx *gorm.DB) (time.Time, time.Time, bool, error) {
	var earliest, latest sql.NullString
	row := tx.Raw(`SELECT
		strftime('%Y-%m-%dT%H:00:00Z', MIN(timestamp)),
		strftime('%Y-%m-%dT%H:00:00Z', MAX(timestamp))
		FROM usage_events
		WHERE accounting_state = 'valid'
			AND token_quality = 'complete'
			AND canonical_cache_write_tokens > 0`).Row()
	if err := row.Scan(&earliest, &latest); err != nil {
		return time.Time{}, time.Time{}, false, fmt.Errorf("load complete cache-write bucket bounds: %w", err)
	}
	if !earliest.Valid || !latest.Valid {
		return time.Time{}, time.Time{}, false, nil
	}
	earliestBucket, err := time.Parse(time.RFC3339, earliest.String)
	if err != nil {
		return time.Time{}, time.Time{}, false, fmt.Errorf("parse earliest complete cache-write bucket %q: %w", earliest.String, err)
	}
	latestBucket, err := time.Parse(time.RFC3339, latest.String)
	if err != nil {
		return time.Time{}, time.Time{}, false, fmt.Errorf("parse latest complete cache-write bucket %q: %w", latest.String, err)
	}
	return earliestBucket, latestBucket, true, nil
}
