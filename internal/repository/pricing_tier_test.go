package repository

import (
	"math"
	"path/filepath"
	"testing"

	"cpa-usage/internal/config"
	"cpa-usage/internal/entities"
)

func TestUsageEventPricingTierPrefersUpstreamObservations(t *testing.T) {
	text := func(v string) *string { return &v }
	for _, test := range []struct {
		name  string
		event entities.UsageEvent
		want  string
	}{
		{name: "no tier is standard", event: entities.UsageEvent{}},
		{name: "requested priority without observations", event: entities.UsageEvent{ServiceTier: "priority"}, want: PricingTierPriority},
		{name: "fast is priority", event: entities.UsageEvent{ServiceTier: " Fast "}, want: PricingTierPriority},
		{name: "effective outranks requested", event: entities.UsageEvent{ServiceTier: "priority", EffectiveServiceTier: text("flex")}, want: PricingTierFlex},
		{name: "response downgrade wins", event: entities.UsageEvent{ServiceTier: "priority", EffectiveServiceTier: text("priority"), ResponseServiceTier: text("default")}},
		{name: "upstream usage tier wins", event: entities.UsageEvent{ResponseServiceTier: text("default"), UpstreamServiceTier: text("PRIORITY")}, want: PricingTierPriority},
		{name: "blank observations are skipped", event: entities.UsageEvent{ServiceTier: "flex", UpstreamServiceTier: text("  "), ResponseServiceTier: text("")}, want: PricingTierFlex},
		{name: "unknown tier is standard", event: entities.UsageEvent{ServiceTier: "scale"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := UsageEventPricingTier(test.event); got != test.want {
				t.Fatalf("tier=%q want %q", got, test.want)
			}
		})
	}
}

func TestPricingTierSQLExpressionMatchesGo(t *testing.T) {
	db, err := OpenDatabase(config.Config{SQLitePath: filepath.Join(t.TempDir(), "tier.db")})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	values := []*string{nil}
	for _, v := range []string{"", " ", "\tpriority\n", "Fast", "flex", "default", "auto", "FLEX "} {
		v := v
		values = append(values, &v)
	}
	for _, upstream := range values {
		for _, response := range values {
			for _, effective := range values {
				for _, requested := range []string{"", "priority", "flex"} {
					event := entities.UsageEvent{ServiceTier: requested, UpstreamServiceTier: upstream, ResponseServiceTier: response, EffectiveServiceTier: effective}
					var got string
					if err := db.Raw("SELECT "+pricingTierSQLExpression("usage_events")+" FROM (SELECT ? AS upstream_service_tier, ? AS response_service_tier, ? AS effective_service_tier, ? AS service_tier) AS usage_events",
						upstream, response, effective, requested).Scan(&got).Error; err != nil {
						t.Fatal(err)
					}
					if want := UsageEventPricingTier(event); got != want {
						t.Fatalf("SQL tier %q != Go tier %q for %+v", got, want, event)
					}
				}
			}
		}
	}
}

func TestCalculateUsageEventCostAppliesServiceTierRates(t *testing.T) {
	quality := "complete"
	value := func(v int64) *int64 { return &v }
	rate := func(v float64) *float64 { return &v }
	base := entities.UsageEvent{UsageAccounting: entities.UsageAccounting{
		AccountingState: AccountingValid, TokenQuality: &quality,
		CanonicalTotalTokens: value(4_000_000), CanonicalInputTokens: value(3_000_000), CanonicalUncachedTokens: value(1_000_000),
		CanonicalCacheReadTokens: value(1_000_000), CanonicalCacheWriteTokens: value(1_000_000), CanonicalOutputTokens: value(1_000_000),
		CanonicalNonReasoningTokens: value(1_000_000), CanonicalReasoningTokens: value(0), CanonicalUnclassifiedTokens: value(0),
	}}
	standard := entities.ModelPriceSetting{PromptPricePer1M: 1, CompletionPricePer1M: 8, CachePricePer1M: 0.1}
	priced := standard
	priced.PriorityPromptPricePer1M, priced.PriorityCompletionPricePer1M, priced.PriorityCachePricePer1M = rate(2), rate(16), rate(0.2)
	priced.FlexPromptPricePer1M, priced.FlexCompletionPricePer1M = rate(0.5), rate(4)
	withCacheWrite := priced
	withCacheWrite.CacheWritePricePer1M = rate(1.25)
	withTierCacheWrite := withCacheWrite
	withTierCacheWrite.PriorityCacheWritePricePer1M = rate(2.5)
	for _, test := range []struct {
		name    string
		tier    string
		pricing entities.ModelPriceSetting
		want    float64
	}{
		{name: "priority without tier rates keeps standard", tier: "priority", pricing: standard, want: 2*1 + 8 + 0.1},
		{name: "priority rates; cache writes follow the tier prompt rate", tier: "priority", pricing: priced, want: 2*2 + 16 + 0.2},
		{name: "flex falls back per rate", tier: "flex", pricing: priced, want: 2*0.5 + 4 + 0.1},
		{name: "standard cache-write rate outranks the tier prompt rate", tier: "priority", pricing: withCacheWrite, want: 2 + 1.25 + 16 + 0.2},
		{name: "tier cache-write rate", tier: "priority", pricing: withTierCacheWrite, want: 2 + 2.5 + 16 + 0.2},
		{name: "standard tier ignores tier rates", tier: "default", pricing: withTierCacheWrite, want: 1 + 1.25 + 8 + 0.1},
	} {
		t.Run(test.name, func(t *testing.T) {
			event := base
			event.ServiceTier = test.tier
			if got := calculateUsageEventCost(event, test.pricing); math.Abs(got-test.want) > 1e-9 {
				t.Fatalf("cost=%v want %v", got, test.want)
			}
		})
	}
}
