package entities

import "testing"

func TestAllIncludesCoreModels(t *testing.T) {
	items := All()
	if len(items) != 9 {
		t.Fatalf("expected 9 core models including quota observations, rollup read models and the CPA instance binding, got %d", len(items))
	}
	if _, ok := items[0].(*UsageEvent); !ok {
		t.Fatalf("expected UsageEvent to be first registered model, got %T", items[0])
	}
	if _, ok := items[1].(*RedisUsageInbox); !ok {
		t.Fatalf("expected RedisUsageInbox to be registered, got %T", items[1])
	}
	if _, ok := items[4].(*QuotaObservation); !ok {
		t.Fatalf("expected QuotaObservation to be registered, got %T", items[4])
	}
	if _, ok := items[5].(*KeyAlias); !ok {
		t.Fatalf("expected KeyAlias to be registered, got %T", items[5])
	}
	if _, ok := items[6].(*UsageRollupBackfillState); !ok {
		t.Fatalf("expected UsageRollupBackfillState to be registered, got %T", items[6])
	}
	if _, ok := items[7].(*UsageRollupHourly); !ok {
		t.Fatalf("expected UsageRollupHourly to be registered, got %T", items[7])
	}
	if _, ok := items[8].(*CPAInstanceBinding); !ok {
		t.Fatalf("expected CPAInstanceBinding to be registered, got %T", items[8])
	}
}
