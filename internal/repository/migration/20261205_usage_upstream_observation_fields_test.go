package migration

import (
	"path/filepath"
	"testing"
	"time"

	"cpa-usage/internal/entities"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAddUsageUpstreamObservationFieldsSchedulesOnlyCompleteCacheWriteBuckets(t *testing.T) {
	for _, test := range []struct {
		name          string
		cacheWrite    int64
		quality       string
		wantScheduled bool
	}{
		{name: "complete cache writes", cacheWrite: 10, quality: "complete", wantScheduled: true},
		{name: "no cache writes", cacheWrite: 0, quality: "complete"},
		{name: "non-complete cache writes", cacheWrite: 10, quality: "inconsistent"},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(testSQLiteDSN(filepath.Join(t.TempDir(), "upstream.db"))), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			defer closeOpenedDatabase(t, db)
			if err := db.Exec(`CREATE TABLE usage_events (id integer PRIMARY KEY, timestamp datetime NOT NULL, accounting_state text NOT NULL DEFAULT 'absent', token_quality text, canonical_cache_write_tokens integer)`).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Exec(`CREATE TABLE usage_rollups_hourly (id integer PRIMARY KEY, request_count integer NOT NULL, canonical_complete_prompt_tokens integer NOT NULL)`).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Exec(`CREATE TABLE model_price_settings (id integer PRIMARY KEY, model text, prompt_price_per1_m real)`).Error; err != nil {
				t.Fatal(err)
			}
			at := time.Date(2026, 11, 30, 9, 20, 0, 0, time.UTC)
			if err := db.Exec(`INSERT INTO usage_events (id, timestamp, accounting_state, token_quality, canonical_cache_write_tokens) VALUES (1, ?, 'valid', ?, ?)`, at, test.quality, test.cacheWrite).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Exec(`INSERT INTO usage_rollups_hourly (id, request_count, canonical_complete_prompt_tokens) VALUES (1, 1, 110)`).Error; err != nil {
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

			if err := addUsageUpstreamObservationFieldsMigration(db); err != nil {
				t.Fatalf("migrate: %v", err)
			}
			for table, columns := range map[string][]string{
				"usage_events":         {"effective_service_tier", "upstream_service_tier", "response_model", "cache_write_5m_tokens", "cache_write_1h_tokens", "upstream_cost_usd", "upstream_cost_is_byok", "upstream_inference_cost_usd"},
				"usage_rollups_hourly": {"canonical_complete_cache_write_tokens", "canonical_complete_cache_write_1h_tokens", "upstream_cost_usd", "upstream_cost_attempts"},
				"model_price_settings": {"cache_write_price_per1_m", "cache_write_1h_price_per1_m"},
			} {
				for _, column := range columns {
					if !db.Migrator().HasColumn(table, column) {
						t.Fatalf("missing %s.%s", table, column)
					}
				}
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
			if err := addUsageUpstreamObservationFieldsMigration(db); err != nil {
				t.Fatalf("re-run must be idempotent: %v", err)
			}
		})
	}
}
