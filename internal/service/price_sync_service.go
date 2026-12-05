package service

import (
	"context"
	"math"
	"sort"
	"strings"

	"cpa-usage/internal/entities"
	"cpa-usage/internal/pricecatalog"
	servicedto "cpa-usage/internal/service/dto"
)

// PriceCatalogFetcher downloads a public price catalog.
type PriceCatalogFetcher interface {
	Fetch(context.Context, pricecatalog.Source) (*pricecatalog.Catalog, error)
}

// PriceSyncProvider previews catalog prices against stored Cost Rates.
type PriceSyncProvider interface {
	PreviewPriceSync(context.Context, pricecatalog.Source) (*servicedto.PriceSyncPreview, error)
}

type priceSyncService struct {
	pricing PricingProvider
	fetcher PriceCatalogFetcher
}

// NewPriceSyncService builds a read-only preview over the models a Cost Rate
// can be saved for (the same used-model list UpdatePricing accepts).
func NewPriceSyncService(pricing PricingProvider, fetcher PriceCatalogFetcher) PriceSyncProvider {
	return &priceSyncService{pricing: pricing, fetcher: fetcher}
}

func (s *priceSyncService) PreviewPriceSync(ctx context.Context, source pricecatalog.Source) (*servicedto.PriceSyncPreview, error) {
	catalog, err := s.fetcher.Fetch(ctx, source)
	if err != nil {
		return nil, err
	}
	usedModels, err := s.pricing.ListUsedModels(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := s.pricing.ListPricing(ctx)
	if err != nil {
		return nil, err
	}
	stored := make(map[string]entities.ModelPriceSetting, len(settings))
	for _, setting := range settings {
		stored[strings.TrimSpace(setting.Model)] = setting
	}
	models := map[string]struct{}{}
	for _, model := range usedModels {
		if model = strings.TrimSpace(model); model != "" {
			models[model] = struct{}{}
		}
	}
	names := make([]string, 0, len(models))
	for model := range models {
		names = append(names, model)
	}
	sort.Strings(names)

	preview := &servicedto.PriceSyncPreview{
		Source:        string(catalog.Source),
		FetchedAt:     catalog.FetchedAt,
		CatalogModels: catalog.Len(),
		Models:        make([]servicedto.PriceSyncModel, 0, len(names)),
	}
	for _, model := range names {
		var current *servicedto.UpdatePricingInput
		if setting, ok := stored[model]; ok {
			current = pricingInputFromSetting(setting)
		}
		price, found, exact := catalog.Lookup(model)
		if !found {
			preview.Models = append(preview.Models, servicedto.PriceSyncModel{Model: model, Status: servicedto.PriceSyncStatusNotFound, Current: current})
			continue
		}
		row := diffCatalogPrice(model, current, price)
		if !exact {
			row.Notes = append(row.Notes, "matched catalog entry "+price.Key+" case-insensitively")
		}
		preview.Models = append(preview.Models, row)
	}
	return preview, nil
}

func pricingInputFromSetting(setting entities.ModelPriceSetting) *servicedto.UpdatePricingInput {
	return &servicedto.UpdatePricingInput{
		Model:                  strings.TrimSpace(setting.Model),
		PromptPricePer1M:       setting.PromptPricePer1M,
		CompletionPricePer1M:   setting.CompletionPricePer1M,
		CachePricePer1M:        setting.CachePricePer1M,
		CacheWritePricePer1M:   setting.CacheWritePricePer1M,
		CacheWrite1hPricePer1M: setting.CacheWrite1hPricePer1M,
		Priority: servicedto.ServiceTierPrices{
			PromptPricePer1M: setting.PriorityPromptPricePer1M, CompletionPricePer1M: setting.PriorityCompletionPricePer1M,
			CachePricePer1M: setting.PriorityCachePricePer1M, CacheWritePricePer1M: setting.PriorityCacheWritePricePer1M,
		},
		Flex: servicedto.ServiceTierPrices{
			PromptPricePer1M: setting.FlexPromptPricePer1M, CompletionPricePer1M: setting.FlexCompletionPricePer1M,
			CachePricePer1M: setting.FlexCachePricePer1M, CacheWritePricePer1M: setting.FlexCacheWritePricePer1M,
		},
	}
}

// diffCatalogPrice merges catalog-stated rates over the stored rates. Rates
// the catalog does not state keep their stored value, so a manual rate is
// only replaced by a rate the catalog actually publishes.
func diffCatalogPrice(model string, current *servicedto.UpdatePricingInput, price pricecatalog.ModelPrice) servicedto.PriceSyncModel {
	proposed := servicedto.UpdatePricingInput{Model: model}
	if current != nil {
		proposed = *current
	}
	var changed, notes []string
	setRequired := func(field string, target *float64, value float64) {
		if current == nil || !samePrice(*target, value) {
			changed = append(changed, field)
		}
		*target = value
	}
	setOptional := func(field string, target **float64, value *float64) {
		if value == nil {
			return
		}
		if *target == nil || !samePrice(**target, *value) {
			changed = append(changed, field)
		}
		rate := *value
		*target = &rate
	}

	setRequired("prompt_price_per_1m", &proposed.PromptPricePer1M, price.Prompt)
	setRequired("completion_price_per_1m", &proposed.CompletionPricePer1M, price.Completion)
	switch {
	case price.Cache != nil:
		setRequired("cache_price_per_1m", &proposed.CachePricePer1M, *price.Cache)
	case current == nil:
		// A new Cost Rate needs a cache rate; without a published one, cache
		// reads are priced like uncached input instead of as free.
		setRequired("cache_price_per_1m", &proposed.CachePricePer1M, price.Prompt)
		notes = append(notes, "catalog states no cache-read rate; cache uses the prompt rate")
	}
	setOptional("cache_write_price_per_1m", &proposed.CacheWritePricePer1M, price.CacheWrite)
	setOptional("cache_write_1h_price_per_1m", &proposed.CacheWrite1hPricePer1M, price.CacheWrite1h)
	setOptional("priority.prompt_price_per_1m", &proposed.Priority.PromptPricePer1M, price.Priority.Prompt)
	setOptional("priority.completion_price_per_1m", &proposed.Priority.CompletionPricePer1M, price.Priority.Completion)
	setOptional("priority.cache_price_per_1m", &proposed.Priority.CachePricePer1M, price.Priority.Cache)
	setOptional("priority.cache_write_price_per_1m", &proposed.Priority.CacheWritePricePer1M, price.Priority.CacheWrite)
	setOptional("flex.prompt_price_per_1m", &proposed.Flex.PromptPricePer1M, price.Flex.Prompt)
	setOptional("flex.completion_price_per_1m", &proposed.Flex.CompletionPricePer1M, price.Flex.Completion)
	setOptional("flex.cache_price_per_1m", &proposed.Flex.CachePricePer1M, price.Flex.Cache)
	setOptional("flex.cache_write_price_per_1m", &proposed.Flex.CacheWritePricePer1M, price.Flex.CacheWrite)

	if price.HasLongContextRates {
		notes = append(notes, "catalog also lists long-context rates; Cost uses these base rates for every request")
	}
	status := servicedto.PriceSyncStatusUnchanged
	switch {
	case current == nil:
		status = servicedto.PriceSyncStatusNew
	case len(changed) > 0:
		status = servicedto.PriceSyncStatusChanged
	}
	return servicedto.PriceSyncModel{
		Model:         model,
		Status:        status,
		CatalogKey:    price.Key,
		Current:       current,
		Proposed:      &proposed,
		ChangedFields: changed,
		Notes:         notes,
	}
}

func samePrice(left float64, right float64) bool {
	return math.Abs(left-right) <= 1e-9
}
