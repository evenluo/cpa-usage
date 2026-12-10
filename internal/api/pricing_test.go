package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cpa-usage/internal/entities"
	"cpa-usage/internal/pricecatalog"
	"cpa-usage/internal/service"
	servicedto "cpa-usage/internal/service/dto"
)

type pricingStub struct {
	usedModels []string
	pricing    []entities.ModelPriceSetting
	updated    *entities.ModelPriceSetting
	lastUpdate *servicedto.UpdatePricingInput
	deleted    string
	err        error
}

func (s pricingStub) ListUsedModels(context.Context) ([]string, error) {
	return s.usedModels, s.err
}

// ListPricing ignores err: the stub's err models UpdatePricing failures, and
// PUT reads stored rates before it updates.
func (s pricingStub) ListPricing(context.Context) ([]entities.ModelPriceSetting, error) {
	return s.pricing, nil
}

func (s *pricingStub) UpdatePricing(_ context.Context, input servicedto.UpdatePricingInput) (*entities.ModelPriceSetting, error) {
	s.lastUpdate = &input
	return s.updated, s.err
}

func (s *pricingStub) DeletePricing(_ context.Context, model string) error {
	s.deleted = model
	return s.err
}

func TestPricingRoutesReturnEmptyResponsesWithoutProvider(t *testing.T) {
	router := NewRouter(nil, nil, nil, nil, AuthConfig{}, nil, "", OptionalProviders{})

	usedReq := httptest.NewRequest(http.MethodGet, "/api/v1/models/used", nil)
	usedResp := httptest.NewRecorder()
	router.ServeHTTP(usedResp, usedReq)
	if usedResp.Code != http.StatusOK || !contains(usedResp.Body.String(), `"models":[]`) {
		t.Fatalf("unexpected used models response: %d %s", usedResp.Code, usedResp.Body.String())
	}

	pricingReq := httptest.NewRequest(http.MethodGet, "/api/v1/pricing", nil)
	pricingResp := httptest.NewRecorder()
	router.ServeHTTP(pricingResp, pricingReq)
	if pricingResp.Code != http.StatusOK || !contains(pricingResp.Body.String(), `"pricing":[]`) {
		t.Fatalf("unexpected pricing response: %d %s", pricingResp.Code, pricingResp.Body.String())
	}
}

func TestPricingRoutesReturnConfiguredData(t *testing.T) {
	router := NewRouter(nil, nil, nil, &pricingStub{
		usedModels: []string{"claude-sonnet"},
		pricing: []entities.ModelPriceSetting{{
			Model:                "claude-sonnet",
			PromptPricePer1M:     3,
			CompletionPricePer1M: 15,
			CachePricePer1M:      0.3,
		}},
	}, AuthConfig{}, nil, "", OptionalProviders{})

	usedReq := httptest.NewRequest(http.MethodGet, "/api/v1/models/used", nil)
	usedResp := httptest.NewRecorder()
	router.ServeHTTP(usedResp, usedReq)
	if usedResp.Code != http.StatusOK || !contains(usedResp.Body.String(), `claude-sonnet`) {
		t.Fatalf("unexpected used models response: %d %s", usedResp.Code, usedResp.Body.String())
	}

	pricingReq := httptest.NewRequest(http.MethodGet, "/api/v1/pricing", nil)
	pricingResp := httptest.NewRecorder()
	router.ServeHTTP(pricingResp, pricingReq)
	if pricingResp.Code != http.StatusOK || !contains(pricingResp.Body.String(), `"prompt_price_per_1m":3`) {
		t.Fatalf("unexpected pricing response: %d %s", pricingResp.Code, pricingResp.Body.String())
	}
}

func TestUpdatePricingRoute(t *testing.T) {
	provider := &pricingStub{
		updated: &entities.ModelPriceSetting{
			Model:                "claude-sonnet",
			PromptPricePer1M:     3,
			CompletionPricePer1M: 15,
			CachePricePer1M:      0.3,
		},
	}
	router := NewRouter(nil, nil, nil, provider, AuthConfig{}, nil, "", OptionalProviders{})

	req := httptest.NewRequest(http.MethodPut, "/api/v1/pricing/claude-sonnet", strings.NewReader(`{"prompt_price_per_1m":3,"completion_price_per_1m":15,"cache_price_per_1m":0.3}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK || !contains(resp.Body.String(), `"model":"claude-sonnet"`) {
		t.Fatalf("unexpected update response: %d %s", resp.Code, resp.Body.String())
	}
}

func TestUpdatePricingRouteAcceptsModelInBody(t *testing.T) {
	provider := &pricingStub{
		updated: &entities.ModelPriceSetting{
			Model:                "openai/gpt-4.1",
			PromptPricePer1M:     3,
			CompletionPricePer1M: 15,
			CachePricePer1M:      0.3,
		},
	}
	router := NewRouter(nil, nil, nil, provider, AuthConfig{}, nil, "", OptionalProviders{})

	req := httptest.NewRequest(http.MethodPut, "/api/v1/pricing", strings.NewReader(`{"model":"openai/gpt-4.1","prompt_price_per_1m":3,"completion_price_per_1m":15,"cache_price_per_1m":0.3}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK || !contains(resp.Body.String(), `"model":"openai/gpt-4.1"`) {
		t.Fatalf("unexpected update response: %d %s", resp.Code, resp.Body.String())
	}
	if provider.lastUpdate == nil || provider.lastUpdate.Model != "openai/gpt-4.1" {
		t.Fatalf("expected model from body to be passed through, got %+v", provider.lastUpdate)
	}
}

func TestDeletePricingRoute(t *testing.T) {
	provider := &pricingStub{}
	router := NewRouter(nil, nil, nil, provider, AuthConfig{}, nil, "", OptionalProviders{})

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/pricing?model=openai%2Fgpt-4.1", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusNoContent {
		t.Fatalf("expected status 204, got %d %s", resp.Code, resp.Body.String())
	}
	if provider.deleted != "openai/gpt-4.1" {
		t.Fatalf("expected model to be deleted, got %q", provider.deleted)
	}
}

func TestUpdatePricingRouteClassifiesSentinelErrorsAsBadRequest(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{name: "unused model", err: service.ModelNotUsedError("ghost-model"), want: `model "ghost-model" has not been used`},
		{name: "model required", err: service.ErrModelRequired, want: "model is required"},
		{name: "negative prices", err: service.ErrPricesMustBeNonNegative, want: "prices must be non-negative"},
		{name: "wrapped unused model", err: fmt.Errorf("update pricing: %w", service.ModelNotUsedError("ghost-model")), want: `update pricing: model "ghost-model" has not been used`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := NewRouter(nil, nil, nil, &pricingStub{err: tc.err}, AuthConfig{}, nil, "", OptionalProviders{})
			req := httptest.NewRequest(http.MethodPut, "/api/v1/pricing/ghost-model", strings.NewReader(`{"prompt_price_per_1m":3,"completion_price_per_1m":15,"cache_price_per_1m":0.3}`))
			req.Header.Set("Content-Type", "application/json")
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)

			var body struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v body=%s", err, resp.Body.String())
			}
			if resp.Code != http.StatusBadRequest || body.Error != tc.want {
				t.Fatalf("unexpected sentinel 400 response: %d %s", resp.Code, resp.Body.String())
			}
		})
	}
}

func TestDeletePricingRouteClassifiesModelRequiredAsBadRequest(t *testing.T) {
	router := NewRouter(nil, nil, nil, &pricingStub{err: service.ErrModelRequired}, AuthConfig{}, nil, "", OptionalProviders{})
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/pricing?model=ghost-model", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v body=%s", err, resp.Body.String())
	}
	if resp.Code != http.StatusBadRequest || body.Error != "model is required" {
		t.Fatalf("unexpected delete 400 response: %d %s", resp.Code, resp.Body.String())
	}
}

func TestUpdatePricingRouteMapsUnexpectedErrorsAsInternal(t *testing.T) {
	router := NewRouter(nil, nil, nil, &pricingStub{err: errors.New("database is nil")}, AuthConfig{}, nil, "", OptionalProviders{})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/pricing/ghost-model", strings.NewReader(`{"prompt_price_per_1m":3,"completion_price_per_1m":15,"cache_price_per_1m":0.3}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusInternalServerError || !contains(resp.Body.String(), "internal server error") {
		t.Fatalf("unexpected update 500 response: %d %s", resp.Code, resp.Body.String())
	}
}

func TestUpdatePricingRouteKeepsOmittedCacheWriteRatesAndClearsExplicitNull(t *testing.T) {
	stored5m, stored1h := 3.75, 6.0
	for _, test := range []struct {
		name           string
		body           string
		wantCacheWrite *float64
		wantCache1h    *float64
	}{
		{name: "omitted fields keep stored rates", body: `{"prompt_price_per_1m":3,"completion_price_per_1m":15,"cache_price_per_1m":0.3}`, wantCacheWrite: &stored5m, wantCache1h: &stored1h},
		{name: "explicit null clears", body: `{"prompt_price_per_1m":3,"completion_price_per_1m":15,"cache_price_per_1m":0.3,"cache_write_price_per_1m":null,"cache_write_1h_price_per_1m":null}`},
		{name: "explicit value replaces", body: `{"prompt_price_per_1m":3,"completion_price_per_1m":15,"cache_price_per_1m":0.3,"cache_write_price_per_1m":4,"cache_write_1h_price_per_1m":null}`, wantCacheWrite: func() *float64 { v := 4.0; return &v }()},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider := &pricingStub{
				pricing: []entities.ModelPriceSetting{{Model: "claude-sonnet", PromptPricePer1M: 3, CacheWritePricePer1M: &stored5m, CacheWrite1hPricePer1M: &stored1h}},
				updated: &entities.ModelPriceSetting{Model: "claude-sonnet"},
			}
			router := NewRouter(nil, nil, nil, provider, AuthConfig{}, nil, "", OptionalProviders{})
			req := httptest.NewRequest(http.MethodPut, "/api/v1/pricing/claude-sonnet", strings.NewReader(test.body))
			req.Header.Set("Content-Type", "application/json")
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)
			if resp.Code != http.StatusOK || provider.lastUpdate == nil {
				t.Fatalf("unexpected update response: %d %s", resp.Code, resp.Body.String())
			}
			if !equalOptionalPrice(provider.lastUpdate.CacheWritePricePer1M, test.wantCacheWrite) || !equalOptionalPrice(provider.lastUpdate.CacheWrite1hPricePer1M, test.wantCache1h) {
				t.Fatalf("cache-write rates: %v %v", provider.lastUpdate.CacheWritePricePer1M, provider.lastUpdate.CacheWrite1hPricePer1M)
			}
		})
	}
}

func equalOptionalPrice(got, want *float64) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	return *got == *want
}

func TestPricingRoutesRoundTripServiceTierRates(t *testing.T) {
	storedPriority, storedFlex := 2.5, 0.625
	stored := entities.ModelPriceSetting{Model: "gpt-5", PromptPricePer1M: 1.25, PriorityPromptPricePer1M: &storedPriority, FlexPromptPricePer1M: &storedFlex}
	for _, test := range []struct {
		name         string
		body         string
		wantPriority *float64
		wantFlex     *float64
		wantPriorOut *float64
	}{
		{name: "omitted tiers keep stored rates", body: `{"prompt_price_per_1m":1.25,"completion_price_per_1m":10,"cache_price_per_1m":0.125}`, wantPriority: &storedPriority, wantFlex: &storedFlex},
		{name: "null clears a tier", body: `{"prompt_price_per_1m":1.25,"completion_price_per_1m":10,"cache_price_per_1m":0.125,"priority":null}`, wantFlex: &storedFlex},
		{name: "object replaces all tier rates", body: `{"prompt_price_per_1m":1.25,"completion_price_per_1m":10,"cache_price_per_1m":0.125,"priority":{"completion_price_per_1m":20}}`, wantFlex: &storedFlex, wantPriorOut: func() *float64 { v := 20.0; return &v }()},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider := &pricingStub{pricing: []entities.ModelPriceSetting{stored}, updated: &stored}
			router := NewRouter(nil, nil, nil, provider, AuthConfig{}, nil, "", OptionalProviders{})
			req := httptest.NewRequest(http.MethodPut, "/api/v1/pricing/gpt-5", strings.NewReader(test.body))
			req.Header.Set("Content-Type", "application/json")
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)
			if resp.Code != http.StatusOK || provider.lastUpdate == nil {
				t.Fatalf("unexpected update response: %d %s", resp.Code, resp.Body.String())
			}
			got := provider.lastUpdate
			if !equalOptionalPrice(got.Priority.PromptPricePer1M, test.wantPriority) || !equalOptionalPrice(got.Flex.PromptPricePer1M, test.wantFlex) ||
				!equalOptionalPrice(got.Priority.CompletionPricePer1M, test.wantPriorOut) {
				t.Fatalf("tier rates: %+v %+v", got.Priority, got.Flex)
			}
		})
	}

	provider := &pricingStub{pricing: []entities.ModelPriceSetting{stored}}
	router := NewRouter(nil, nil, nil, provider, AuthConfig{}, nil, "", OptionalProviders{})
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/pricing", nil))
	if resp.Code != http.StatusOK || !contains(resp.Body.String(), `"priority":{"prompt_price_per_1m":2.5,"completion_price_per_1m":null,"cache_price_per_1m":null,"cache_write_price_per_1m":null}`) ||
		!contains(resp.Body.String(), `"flex":{"prompt_price_per_1m":0.625`) {
		t.Fatalf("list tier rates: %d %s", resp.Code, resp.Body.String())
	}
}

type priceSyncStub struct {
	preview *servicedto.PriceSyncPreview
	err     error
	source  pricecatalog.Source
}

func (s *priceSyncStub) PreviewPriceSync(_ context.Context, source pricecatalog.Source) (*servicedto.PriceSyncPreview, error) {
	s.source = source
	return s.preview, s.err
}

func TestPriceSyncPreviewRoute(t *testing.T) {
	prompt := 2.5
	stub := &priceSyncStub{preview: &servicedto.PriceSyncPreview{
		Source: "litellm", CatalogModels: 3,
		Models: []servicedto.PriceSyncModel{
			{Model: "gpt-5", Status: servicedto.PriceSyncStatusChanged, CatalogKey: "gpt-5",
				Current:       &servicedto.UpdatePricingInput{Model: "gpt-5", PromptPricePer1M: 1.25},
				Proposed:      &servicedto.UpdatePricingInput{Model: "gpt-5", PromptPricePer1M: 1.25, Priority: servicedto.ServiceTierPrices{PromptPricePer1M: &prompt}},
				ChangedFields: []string{"priority.prompt_price_per_1m"}},
			{Model: "unknown", Status: servicedto.PriceSyncStatusNotFound},
		},
	}}
	router := NewRouter(nil, nil, nil, nil, AuthConfig{}, nil, "", OptionalProviders{PriceSync: stub})
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/pricing/sync/preview?source=litellm", nil))
	body := resp.Body.String()
	if resp.Code != http.StatusOK || stub.source != pricecatalog.SourceLiteLLM ||
		!contains(body, `"changed_fields":["priority.prompt_price_per_1m"]`) || !contains(body, `"priority":{"prompt_price_per_1m":2.5`) ||
		!contains(body, `{"model":"unknown","status":"not_found","catalog_key":"","current":null,"proposed":null,"changed_fields":[],"notes":[]}`) {
		t.Fatalf("preview: %d %s", resp.Code, body)
	}

	resp = httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/pricing/sync/preview?source=openrouter", nil))
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("unknown source: %d %s", resp.Code, resp.Body.String())
	}

	stub.err = fmt.Errorf("wrapped: %w", pricecatalog.ErrUnknownSource)
	resp = httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/pricing/sync/preview?source=litellm", nil))
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("provider unknown source: %d %s", resp.Code, resp.Body.String())
	}

	stub.err = errors.New("dial tcp: timeout")
	resp = httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/pricing/sync/preview?source=models.dev", nil))
	if resp.Code != http.StatusBadGateway || contains(resp.Body.String(), "dial tcp") {
		t.Fatalf("fetch failure: %d %s", resp.Code, resp.Body.String())
	}
}
