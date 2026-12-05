package pricecatalog

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ParseLiteLLM parses LiteLLM's model_prices_and_context_window.json. Only
// top-level entries without a provider prefix ("gpt-5", not "azure/gpt-5")
// are kept: prefixed keys are resellers or clouds with their own prices.
// LiteLLM rates are USD per token.
func ParseLiteLLM(body []byte, fetchedAt time.Time) (*Catalog, error) {
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(body, &entries); err != nil {
		return nil, fmt.Errorf("parse litellm catalog: %w", err)
	}
	catalog := newCatalog(SourceLiteLLM, fetchedAt)
	keys := make([]string, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	// Sorted so a case-insensitive collision resolves deterministically.
	sort.Strings(keys)
	for _, key := range keys {
		raw := entries[key]
		if key == "sample_spec" || strings.Contains(key, "/") {
			continue
		}
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			continue
		}
		perToken := func(name string) *float64 {
			value, ok := fields[name].(float64)
			if !ok || !validRate(value) {
				return nil
			}
			rate := roundRate(value * 1e6)
			return &rate
		}
		prompt, completion := perToken("input_cost_per_token"), perToken("output_cost_per_token")
		if prompt == nil || completion == nil || !pricedEntry(*prompt, *completion) {
			continue
		}
		longContext := false
		for name := range fields {
			if strings.Contains(name, "_cost_") && strings.Contains(name, "_above_") && strings.HasSuffix(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(name, "_priority"), "_flex"), "_batches"), "_tokens") {
				longContext = true
				break
			}
		}
		catalog.add(key, ModelPrice{
			Key:          key,
			Prompt:       *prompt,
			Completion:   *completion,
			Cache:        perToken("cache_read_input_token_cost"),
			CacheWrite:   perToken("cache_creation_input_token_cost"),
			CacheWrite1h: perToken("cache_creation_input_token_cost_above_1hr"),
			Priority: TierPrices{
				Prompt:     perToken("input_cost_per_token_priority"),
				Completion: perToken("output_cost_per_token_priority"),
				Cache:      perToken("cache_read_input_token_cost_priority"),
				CacheWrite: perToken("cache_creation_input_token_cost_priority"),
			},
			Flex: TierPrices{
				Prompt:     perToken("input_cost_per_token_flex"),
				Completion: perToken("output_cost_per_token_flex"),
				Cache:      perToken("cache_read_input_token_cost_flex"),
				CacheWrite: perToken("cache_creation_input_token_cost_flex"),
			},
			HasLongContextRates: longContext,
		})
	}
	if catalog.Len() == 0 {
		return nil, fmt.Errorf("parse litellm catalog: no priced models")
	}
	return catalog, nil
}

// modelsDevFirstPartyProviders are models.dev provider ids of model makers'
// own APIs, in preference order. A model listed by several providers takes
// the first of these; listed only by resellers, it is used only when exactly
// one provider lists it, because reseller prices differ.
var modelsDevFirstPartyProviders = []string{
	"openai", "anthropic", "google", "xai", "deepseek", "mistral",
	"moonshotai", "alibaba", "zhipuai", "zai", "minimax",
}

type modelsDevProvider struct {
	Models map[string]struct {
		Cost *struct {
			Input      *float64 `json:"input"`
			Output     *float64 `json:"output"`
			CacheRead  *float64 `json:"cache_read"`
			CacheWrite *float64 `json:"cache_write"`
		} `json:"cost"`
	} `json:"models"`
}

// ParseModelsDev parses https://models.dev/api.json (USD per 1M tokens). It
// carries no service-tier or 1h cache-write rates.
func ParseModelsDev(body []byte, fetchedAt time.Time) (*Catalog, error) {
	var providers map[string]modelsDevProvider
	if err := json.Unmarshal(body, &providers); err != nil {
		return nil, fmt.Errorf("parse models.dev catalog: %w", err)
	}
	candidates := map[string]map[string]ModelPrice{}
	providerIDs := make([]string, 0, len(providers))
	for providerID := range providers {
		providerIDs = append(providerIDs, providerID)
	}
	sort.Strings(providerIDs)
	for _, providerID := range providerIDs {
		for modelID, model := range providers[providerID].Models {
			cost := model.Cost
			if cost == nil || cost.Input == nil || cost.Output == nil || !validRate(*cost.Input) || !validRate(*cost.Output) || !pricedEntry(*cost.Input, *cost.Output) {
				continue
			}
			optional := func(value *float64) *float64 {
				if value == nil || !validRate(*value) {
					return nil
				}
				rate := roundRate(*value)
				return &rate
			}
			if candidates[modelID] == nil {
				candidates[modelID] = map[string]ModelPrice{}
			}
			candidates[modelID][providerID] = ModelPrice{
				Key:        providerID + "/" + modelID,
				Prompt:     roundRate(*cost.Input),
				Completion: roundRate(*cost.Output),
				Cache:      optional(cost.CacheRead),
				CacheWrite: optional(cost.CacheWrite),
			}
		}
	}
	catalog := newCatalog(SourceModelsDev, fetchedAt)
	modelIDs := make([]string, 0, len(candidates))
	for modelID := range candidates {
		modelIDs = append(modelIDs, modelID)
	}
	sort.Strings(modelIDs)
	for _, modelID := range modelIDs {
		if price, ok := selectModelsDevCandidate(candidates[modelID]); ok {
			catalog.add(modelID, price)
		}
	}
	if catalog.Len() == 0 {
		return nil, fmt.Errorf("parse models.dev catalog: no priced models")
	}
	return catalog, nil
}

func selectModelsDevCandidate(byProvider map[string]ModelPrice) (ModelPrice, bool) {
	for _, providerID := range modelsDevFirstPartyProviders {
		if price, ok := byProvider[providerID]; ok {
			return price, true
		}
	}
	if len(byProvider) == 1 {
		for _, price := range byProvider {
			return price, true
		}
	}
	return ModelPrice{}, false
}
