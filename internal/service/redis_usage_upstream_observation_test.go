package service

import (
	"testing"

	"cpa-usage/internal/entities"
	"cpa-usage/internal/repository"
)

func TestV8UpstreamObservationFixturesSurviveSafeProjection(t *testing.T) {
	t.Run("claude cache TTL split, tiers and response model", func(t *testing.T) {
		event := assertAccountingProjection(t, accountingFixture(t, "v8.1.15-claude-cache-ttl"))
		if !equalOptionalInt64(event.CacheWrite5mTokens, 4) || !equalOptionalInt64(event.CacheWrite1hTokens, 6) {
			t.Fatalf("cache-write TTL split: 5m=%v 1h=%v", event.CacheWrite5mTokens, event.CacheWrite1hTokens)
		}
		if !equalOptionalString(event.EffectiveServiceTier, "auto") || !equalOptionalString(event.UpstreamServiceTier, "standard") ||
			!equalOptionalString(event.ResponseServiceTier, "standard") || !equalOptionalString(event.ResponseModel, "fixture-model-20261101") {
			t.Fatalf("tier/model observations: %+v", event.UsageUpstreamObservation)
		}
		if event.UpstreamCostUSD != nil || event.UpstreamCostIsBYOK != nil || event.UpstreamInferenceCostUSD != nil {
			t.Fatalf("fabricated upstream cost: %+v", event.UsageUpstreamObservation)
		}
		facts := repository.InterpretUsageAttempt(event)
		if facts.UpstreamCost != nil || !equalOptionalInt64(facts.Accounting.Input.CacheWrite1hTokens, 6) {
			t.Fatalf("attempt facts: %+v", facts)
		}
	})
	t.Run("openrouter BYOK cost", func(t *testing.T) {
		event := assertAccountingProjection(t, accountingFixture(t, "v8.1.15-openrouter-cost"))
		if event.UpstreamCostUSD == nil || *event.UpstreamCostUSD != 0.0042 || event.UpstreamCostIsBYOK == nil || !*event.UpstreamCostIsBYOK ||
			event.UpstreamInferenceCostUSD == nil || *event.UpstreamInferenceCostUSD != 0.084 {
			t.Fatalf("upstream cost: %+v", event.UsageUpstreamObservation)
		}
		if !equalOptionalString(event.EffectiveServiceTier, "priority") || !equalOptionalString(event.UpstreamServiceTier, "flex") {
			t.Fatalf("tiers: %+v", event.UsageUpstreamObservation)
		}
		if event.CacheWrite5mTokens != nil || event.CacheWrite1hTokens != nil {
			t.Fatalf("fabricated TTL split: %+v", event.UsageUpstreamObservation)
		}
	})
	t.Run("xai cost ticks", func(t *testing.T) {
		event := assertAccountingProjection(t, accountingFixture(t, "v8.1.15-xai-ticks"))
		if event.UpstreamCostUSD == nil || *event.UpstreamCostUSD != 0.00375 || event.UpstreamCostIsBYOK != nil {
			t.Fatalf("ticks conversion: %+v", event.UsageUpstreamObservation)
		}
		if event.EffectiveServiceTier != nil || event.UpstreamServiceTier != nil || !equalOptionalString(event.ResponseModel, "fixture-model-substitute") {
			t.Fatalf("observations: %+v", event.UsageUpstreamObservation)
		}
	})
	t.Run("v7.2.152 producer leaves every observation absent", func(t *testing.T) {
		event := assertAccountingProjection(t, accountingFixture(t, "v7.2.152-independent"))
		if event.UsageUpstreamObservation != (entities.UsageUpstreamObservation{}) {
			t.Fatalf("older producer gained observations: %+v", event.UsageUpstreamObservation)
		}
	})
}

func TestV8UpstreamObservationRejectsUnusableValuesWithoutRejectingAttempt(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(map[string]any)
		check  func(t *testing.T, fiveMinute, oneHour *int64, cost *float64)
	}{
		{
			name: "TTL split exceeds cache write",
			mutate: func(d map[string]any) {
				d["tokens"].(map[string]any)["cache_creation_5m_tokens"] = 8
				d["tokens"].(map[string]any)["cache_creation_1h_tokens"] = 6
			},
			check: func(t *testing.T, fiveMinute, oneHour *int64, _ *float64) {
				if fiveMinute != nil || oneHour != nil {
					t.Fatalf("contradictory TTL split retained: %v %v", fiveMinute, oneHour)
				}
			},
		},
		{
			name:   "negative TTL value",
			mutate: func(d map[string]any) { d["tokens"].(map[string]any)["cache_creation_1h_tokens"] = -1 },
			check: func(t *testing.T, fiveMinute, oneHour *int64, _ *float64) {
				if fiveMinute != nil || oneHour != nil {
					t.Fatalf("negative TTL split retained: %v %v", fiveMinute, oneHour)
				}
			},
		},
		{
			name:   "negative cost",
			mutate: func(d map[string]any) { d["cost_details"] = map[string]any{"cost": -0.5} },
			check: func(t *testing.T, _, _ *int64, cost *float64) {
				if cost != nil {
					t.Fatalf("negative cost retained: %v", *cost)
				}
			},
		},
		{
			name:   "cost preferred over ticks",
			mutate: func(d map[string]any) { d["cost_details"] = map[string]any{"cost": 0.25, "cost_in_usd_ticks": 1} },
			check: func(t *testing.T, _, _ *int64, cost *float64) {
				if cost == nil || *cost != 0.25 {
					t.Fatalf("cost: %v", cost)
				}
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			message := mutateFixture(t, "v8.1.15-claude-cache-ttl", test.mutate)
			event := assertAccountingProjection(t, message)
			if event.CanonicalTotalTokens == nil || *event.CanonicalTotalTokens != 180 {
				t.Fatalf("attempt lost canonical facts: %+v", event)
			}
			test.check(t, event.CacheWrite5mTokens, event.CacheWrite1hTokens, event.UpstreamCostUSD)
		})
	}
}

func equalOptionalInt64(value *int64, want int64) bool { return value != nil && *value == want }

func equalOptionalString(value *string, want string) bool { return value != nil && *value == want }
