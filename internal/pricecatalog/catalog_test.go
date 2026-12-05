package pricecatalog

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const liteLLMFixture = `{
  "sample_spec": {"input_cost_per_token": 0, "output_cost_per_token": 0},
  "gpt-5": {
    "input_cost_per_token": 1.25e-06, "output_cost_per_token": 1e-05, "cache_read_input_token_cost": 1.25e-07,
    "input_cost_per_token_priority": 2.5e-06, "output_cost_per_token_priority": 2e-05, "cache_read_input_token_cost_priority": 2.5e-07,
    "input_cost_per_token_flex": 6.25e-07, "output_cost_per_token_flex": 5e-06, "cache_read_input_token_cost_flex": 6.25e-08,
    "litellm_provider": "openai", "mode": "chat"
  },
  "claude-sonnet-4-5": {
    "input_cost_per_token": 3e-06, "output_cost_per_token": 1.5e-05, "cache_read_input_token_cost": 3e-07,
    "cache_creation_input_token_cost": 3.75e-06, "cache_creation_input_token_cost_above_1hr": 6e-06,
    "litellm_provider": "anthropic", "mode": "chat"
  },
  "azure/gpt-5": {"input_cost_per_token": 9e-06, "output_cost_per_token": 9e-05},
  "image-model": {"output_cost_per_image": 0.04},
  "bad-rate": {"input_cost_per_token": -1, "output_cost_per_token": 1e-06},
  "placeholder-free": {"input_cost_per_token": 0, "output_cost_per_token": 0},
  "gpt-5-long": {"input_cost_per_token": 1e-06, "output_cost_per_token": 2e-06, "output_cost_per_token_above_272k_tokens_priority": 4e-06, "cache_creation_input_token_cost_above_1hr": 2e-06}
}`

func TestParseLiteLLMNormalizesPerTokenRatesAndSkipsPrefixedKeys(t *testing.T) {
	catalog, err := ParseLiteLLM([]byte(liteLLMFixture), time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if catalog.Len() != 3 {
		t.Fatalf("catalog models = %d, want 3 (gpt-5, gpt-5-long, claude-sonnet-4-5)", catalog.Len())
	}
	gpt, ok, exact := catalog.Lookup("GPT-5")
	if !ok || exact || gpt.HasLongContextRates || gpt.Key != "gpt-5" || gpt.Prompt != 1.25 || gpt.Completion != 10 || *gpt.Cache != 0.125 || gpt.CacheWrite != nil {
		t.Fatalf("gpt-5 = %+v", gpt)
	}
	if *gpt.Priority.Prompt != 2.5 || *gpt.Priority.Completion != 20 || *gpt.Priority.Cache != 0.25 || gpt.Priority.CacheWrite != nil ||
		*gpt.Flex.Prompt != 0.625 || *gpt.Flex.Cache != 0.0625 {
		t.Fatalf("gpt-5 tiers = %+v %+v", gpt.Priority, gpt.Flex)
	}
	claude, _, _ := catalog.Lookup("claude-sonnet-4-5")
	if *claude.CacheWrite != 3.75 || *claude.CacheWrite1h != 6 || claude.Priority.Prompt != nil || claude.HasLongContextRates {
		t.Fatalf("claude = %+v", claude)
	}
	if long, _, _ := catalog.Lookup("gpt-5-long"); !long.HasLongContextRates {
		t.Fatalf("long-context rates not flagged: %+v", long)
	}
	if _, ok, _ := catalog.Lookup("bad-rate"); ok {
		t.Fatal("negative rates must be skipped")
	}
	if _, ok, _ := catalog.Lookup("placeholder-free"); ok {
		t.Fatal("all-zero placeholder rates must be skipped")
	}
	if _, ok, _ := catalog.Lookup("gpt-5-mini"); ok {
		t.Fatal("lookup must not guess families")
	}
}

const modelsDevFixture = `{
  "openrouter": {"models": {"gpt-5": {"cost": {"input": 9, "output": 90}}, "only-reseller": {"cost": {"input": 1, "output": 2}}, "two-resellers": {"cost": {"input": 1, "output": 2}}}},
  "openai": {"models": {"gpt-5": {"cost": {"input": 1.25, "output": 10, "cache_read": 0.125}}}},
  "vercel": {"models": {"two-resellers": {"cost": {"input": 3, "output": 4}}}},
  "anthropic": {"models": {"claude-sonnet-4-5": {"cost": {"input": 3, "output": 15, "cache_read": 0.3, "cache_write": 3.75}}, "free": {}, "zero": {"cost": {"input": 0, "output": 0}}}}
}`

func TestParseModelsDevPrefersFirstPartyProviders(t *testing.T) {
	catalog, err := ParseModelsDev([]byte(modelsDevFixture), time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	gpt, ok, _ := catalog.Lookup("gpt-5")
	if !ok || gpt.Key != "openai/gpt-5" || gpt.Prompt != 1.25 || *gpt.Cache != 0.125 || gpt.CacheWrite1h != nil || gpt.Priority.Prompt != nil {
		t.Fatalf("gpt-5 = %+v", gpt)
	}
	if _, ok, _ := catalog.Lookup("zero"); ok {
		t.Fatal("zero-priced listings must be skipped")
	}
	claude, _, _ := catalog.Lookup("claude-sonnet-4-5")
	if claude.Key != "anthropic/claude-sonnet-4-5" || *claude.CacheWrite != 3.75 {
		t.Fatalf("claude = %+v", claude)
	}
	if reseller, ok, _ := catalog.Lookup("only-reseller"); !ok || reseller.Key != "openrouter/only-reseller" {
		t.Fatalf("single reseller listing = %+v %v", reseller, ok)
	}
	if _, ok, _ := catalog.Lookup("two-resellers"); ok {
		t.Fatal("conflicting reseller listings must stay unmatched")
	}
}

func TestFetcherDownloadsAndRejectsBadResponses(t *testing.T) {
	status := http.StatusOK
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.WriteHeader(status)
		_, _ = w.Write([]byte(liteLLMFixture))
	}))
	defer server.Close()
	fetcher := NewFetcher()
	fetcher.urls = map[Source]string{SourceLiteLLM: server.URL}
	now := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	fetcher.now = func() time.Time { return now }
	catalog, err := fetcher.Fetch(context.Background(), SourceLiteLLM)
	if err != nil || catalog.Len() != 3 || catalog.Source != SourceLiteLLM {
		t.Fatalf("fetch = %+v, %v", catalog, err)
	}
	if _, err := fetcher.Fetch(context.Background(), SourceLiteLLM); err != nil || requests != 1 {
		t.Fatalf("cached fetch: requests=%d err=%v", requests, err)
	}
	now = now.Add(catalogCacheTTL)
	status = http.StatusBadGateway
	if _, err := fetcher.Fetch(context.Background(), SourceLiteLLM); err == nil {
		t.Fatal("non-200 must fail")
	}
	if _, err := fetcher.Fetch(context.Background(), SourceModelsDev); !errors.Is(err, ErrUnknownSource) {
		t.Fatalf("unconfigured source: %v", err)
	}
	if _, err := ParseSource("openrouter"); !errors.Is(err, ErrUnknownSource) {
		t.Fatalf("parse source: %v", err)
	}
}

func TestFetcherRejectsOversizedCatalog(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		chunk := make([]byte, 1<<20)
		for written := 0; written <= maxCatalogBytes; written += len(chunk) {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	defer server.Close()
	fetcher := NewFetcher()
	fetcher.urls = map[Source]string{SourceLiteLLM: server.URL}
	if _, err := fetcher.Fetch(context.Background(), SourceLiteLLM); !errors.Is(err, errCatalogTooBig) {
		t.Fatalf("oversized catalog: %v", err)
	}
}
