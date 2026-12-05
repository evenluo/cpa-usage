package migration

import (
	"path/filepath"
	"testing"
	"time"

	"cpa-usage/internal/entities"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAddServiceTierPricingRekeysRollupsAndSchedulesOnlyTieredBuckets(t *testing.T) {
	for _, test := range []struct {
		name          string
		requested     string
		upstream      any
		wantScheduled bool
	}{
		{name: "requested priority", requested: "priority", wantScheduled: true},
		{name: "upstream flex", upstream: "flex", wantScheduled: true},
		{name: "requested priority answered as default", requested: "priority", upstream: "default"},
		{name: "no tier", requested: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(testSQLiteDSN(filepath.Join(t.TempDir(), "tier.db"))), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			defer closeOpenedDatabase(t, db)
			if err := db.Exec(`CREATE TABLE usage_events (id integer PRIMARY KEY, timestamp datetime NOT NULL, service_tier text NOT NULL DEFAULT '', response_service_tier text, effective_service_tier text, upstream_service_tier text)`).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Exec(`CREATE TABLE usage_rollups_hourly (id integer PRIMARY KEY, bucket_start datetime NOT NULL, provider text NOT NULL, model text NOT NULL, auth_type text NOT NULL, auth_index text NOT NULL, api_key_identity text NOT NULL, request_count integer NOT NULL)`).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Exec(`CREATE UNIQUE INDEX uniq_usage_rollups_hourly_dimensions ON usage_rollups_hourly (bucket_start, provider, model, auth_type, auth_index, api_key_identity)`).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Exec(`CREATE TABLE model_price_settings (id integer PRIMARY KEY, model text, prompt_price_per1_m real)`).Error; err != nil {
				t.Fatal(err)
			}
			at := time.Date(2026, 11, 30, 9, 20, 0, 0, time.UTC)
			if err := db.Exec(`INSERT INTO usage_events (id, timestamp, service_tier, upstream_service_tier) VALUES (1, ?, ?, ?)`, at, test.requested, test.upstream).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Exec(`INSERT INTO usage_rollups_hourly (id, bucket_start, provider, model, auth_type, auth_index, api_key_identity, request_count) VALUES (1, ?, 'p', 'm', 'oauth', 'a', '', 1)`, at.Truncate(time.Hour)).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.AutoMigrate(&entities.UsageRollupBackfillState{}); err != nil {
				t.Fatal(err)
			}
			completed := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			if err := db.Create(&entities.UsageRollupBackfillState{
				Name: entities.UsageRollupBackfillStateName, Status: "completed", TargetBucketStart: &completed, CoveredBucketStart: &completed, CompletedAt: &completed,
			}).Error; err != nil {
				t.Fatal(err)
			}

			for run := 0; run < 2; run++ {
				if err := addServiceTierPricingMigration(db); err != nil {
					t.Fatalf("migrate run %d: %v", run, err)
				}
			}
			for _, column := range []string{
				"priority_prompt_price_per1_m", "priority_completion_price_per1_m", "priority_cache_price_per1_m", "priority_cache_write_price_per1_m",
				"flex_prompt_price_per1_m", "flex_completion_price_per1_m", "flex_cache_price_per1_m", "flex_cache_write_price_per1_m",
			} {
				if !db.Migrator().HasColumn("model_price_settings", column) {
					t.Fatalf("missing model_price_settings.%s", column)
				}
			}
			// The same dimensions may now hold one row per pricing tier.
			if err := db.Exec(`INSERT INTO usage_rollups_hourly (id, bucket_start, provider, model, auth_type, auth_index, api_key_identity, pricing_tier, request_count) VALUES (2, ?, 'p', 'm', 'oauth', 'a', '', 'priority', 1)`, at.Truncate(time.Hour)).Error; err != nil {
				t.Fatalf("insert second tier row: %v", err)
			}
			if err := db.Exec(`INSERT INTO usage_rollups_hourly (id, bucket_start, provider, model, auth_type, auth_index, api_key_identity, pricing_tier, request_count) VALUES (3, ?, 'p', 'm', 'oauth', 'a', '', 'priority', 1)`, at.Truncate(time.Hour)).Error; err == nil {
				t.Fatal("duplicate tier row must violate the dimension index")
			}
			var existingTier string
			if err := db.Raw(`SELECT pricing_tier FROM usage_rollups_hourly WHERE id = 1`).Scan(&existingTier).Error; err != nil || existingTier != "" {
				t.Fatalf("existing rollup tier=%q err=%v", existingTier, err)
			}
			var state entities.UsageRollupBackfillState
			if err := db.First(&state).Error; err != nil {
				t.Fatal(err)
			}
			scheduled := state.Status == entities.UsageRollupBackfillStateStatusPending
			if scheduled != test.wantScheduled {
				t.Fatalf("scheduled=%v want %v: %+v", scheduled, test.wantScheduled, state)
			}
			if scheduled && (state.CoveredBucketStart == nil || !state.CoveredBucketStart.Equal(at.Truncate(time.Hour).Add(-time.Hour)) ||
				state.TargetBucketStart == nil || !state.TargetBucketStart.Equal(at.Truncate(time.Hour))) {
				t.Fatalf("backfill bounds: %+v", state)
			}
		})
	}
}
