package repository

import (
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
