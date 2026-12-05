package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"cpa-usage/internal/entities"
	"cpa-usage/internal/pricecatalog"
	servicedto "cpa-usage/internal/service/dto"
)

type priceSyncPricingStub struct {
	used     []string
	settings []entities.ModelPriceSetting
}

func (s priceSyncPricingStub) ListUsedModels(context.Context) ([]string, error) { return s.used, nil }
func (s priceSyncPricingStub) ListPricing(context.Context) ([]entities.ModelPriceSetting, error) {
	return s.settings, nil
}
func (priceSyncPricingStub) UpdatePricing(context.Context, servicedto.UpdatePricingInput) (*entities.ModelPriceSetting, error) {
	return nil, errors.New("preview must not write")
}
func (priceSyncPricingStub) DeletePricing(context.Context, string) error {
	return errors.New("preview must not write")
}

type catalogFetcherStub struct {
	catalog *pricecatalog.Catalog
	err     error
}

func (s catalogFetcherStub) Fetch(context.Context, pricecatalog.Source) (*pricecatalog.Catalog, error) {
	return s.catalog, s.err
}

func TestPreviewPriceSyncDiffsOnlyCatalogStatedRates(t *testing.T) {
	catalog, err := pricecatalog.ParseLiteLLM([]byte(`{
		"gpt-5": {"input_cost_per_token": 1.25e-06, "output_cost_per_token": 1e-05, "cache_read_input_token_cost": 1.25e-07,
			"input_cost_per_token_priority": 2.5e-06, "output_cost_per_token_priority": 2e-05},
		"claude-sonnet-4-5": {"input_cost_per_token": 3e-06, "output_cost_per_token": 1.5e-05, "cache_read_input_token_cost": 3e-07,
			"cache_creation_input_token_cost": 3.75e-06},
		"no-cache-model": {"input_cost_per_token": 2e-06, "output_cost_per_token": 4e-06},
		"Long-Model": {"input_cost_per_token": 1e-06, "output_cost_per_token": 2e-06, "cache_read_input_token_cost": 1e-07, "input_cost_per_token_above_272k_tokens": 2e-06}
	}`), time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	manual1h := 7.0
	pricing := priceSyncPricingStub{
		used: []string{"gpt-5", "no-cache-model", "unknown-model", "claude-sonnet-4-5", "long-model"},
		settings: []entities.ModelPriceSetting{
			// Matches the catalog except for the priority rates it lacks.
			{Model: "gpt-5", PromptPricePer1M: 1.25, CompletionPricePer1M: 10, CachePricePer1M: 0.125},
			// Same rates; a manual 1h rate the catalog omits must survive.
			{Model: "claude-sonnet-4-5", PromptPricePer1M: 3, CompletionPricePer1M: 15, CachePricePer1M: 0.3, CacheWritePricePer1M: func() *float64 { v := 3.75; return &v }(), CacheWrite1hPricePer1M: &manual1h},
			{Model: "stored-only", PromptPricePer1M: 1, CompletionPricePer1M: 1, CachePricePer1M: 1},
		},
	}
	preview, err := NewPriceSyncService(pricing, catalogFetcherStub{catalog: catalog}).PreviewPriceSync(context.Background(), pricecatalog.SourceLiteLLM)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Source != "litellm" || preview.CatalogModels != 4 || !preview.FetchedAt.Equal(time.Unix(100, 0)) {
		t.Fatalf("preview header: %+v", preview)
	}
	byModel := map[string]servicedto.PriceSyncModel{}
	var order []string
	for _, model := range preview.Models {
		byModel[model.Model] = model
		order = append(order, model.Model)
	}
	// stored-only is not a used model, so UpdatePricing would reject it.
	if !reflect.DeepEqual(order, []string{"claude-sonnet-4-5", "gpt-5", "long-model", "no-cache-model", "unknown-model"}) {
		t.Fatalf("models: %v", order)
	}
	gpt := byModel["gpt-5"]
	if gpt.Status != servicedto.PriceSyncStatusChanged || !reflect.DeepEqual(gpt.ChangedFields, []string{"priority.prompt_price_per_1m", "priority.completion_price_per_1m"}) ||
		*gpt.Proposed.Priority.PromptPricePer1M != 2.5 || gpt.Current.Priority.PromptPricePer1M != nil {
		t.Fatalf("gpt-5: %+v", gpt)
	}
	claude := byModel["claude-sonnet-4-5"]
	if claude.Status != servicedto.PriceSyncStatusUnchanged || len(claude.ChangedFields) != 0 || *claude.Proposed.CacheWrite1hPricePer1M != 7 {
		t.Fatalf("claude: %+v", claude)
	}
	fresh := byModel["no-cache-model"]
	if fresh.Status != servicedto.PriceSyncStatusNew || fresh.Current != nil || fresh.Proposed.CachePricePer1M != 2 || len(fresh.Notes) != 1 {
		t.Fatalf("new model: %+v", fresh)
	}
	if long := byModel["long-model"]; long.Status != servicedto.PriceSyncStatusNew || long.CatalogKey != "Long-Model" ||
		!reflect.DeepEqual(long.Notes, []string{"catalog also lists long-context rates; Cost uses these base rates for every request", "matched catalog entry Long-Model case-insensitively"}) {
		t.Fatalf("long-model: %+v", long)
	}
	if byModel["unknown-model"].Status != servicedto.PriceSyncStatusNotFound || byModel["unknown-model"].Proposed != nil {
		t.Fatalf("unknown: %+v", byModel["unknown-model"])
	}

	if _, err := NewPriceSyncService(pricing, catalogFetcherStub{err: errors.New("offline")}).PreviewPriceSync(context.Background(), pricecatalog.SourceLiteLLM); err == nil {
		t.Fatal("fetch failure must surface")
	}
}
