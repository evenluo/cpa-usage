// Package pricecatalog fetches public model price catalogs (LiteLLM and
// models.dev) and normalizes them to per-1M USD rates. It never writes Cost
// Rates: callers diff a catalog against stored rates and let the operator
// confirm each change.
package pricecatalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Source names a supported public catalog.
type Source string

const (
	SourceLiteLLM   Source = "litellm"
	SourceModelsDev Source = "models.dev"
)

const (
	liteLLMCatalogURL   = "https://raw.githubusercontent.com/BerriAI/litellm/main/model_prices_and_context_window.json"
	modelsDevCatalogURL = "https://models.dev/api.json"
	defaultFetchTimeout = 30 * time.Second
	// maxCatalogBytes bounds a catalog download; both catalogs are a few MiB.
	maxCatalogBytes = 32 << 20
	// catalogCacheTTL reuses a download across preview clicks and tabs.
	catalogCacheTTL = 5 * time.Minute
)

var (
	ErrUnknownSource = errors.New("unknown price catalog source")
	errCatalogTooBig = errors.New("price catalog exceeds size limit")
)

// ParseSource validates a source name from a request.
func ParseSource(value string) (Source, error) {
	switch Source(strings.TrimSpace(value)) {
	case SourceLiteLLM:
		return SourceLiteLLM, nil
	case SourceModelsDev:
		return SourceModelsDev, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnknownSource, value)
	}
}

// TierPrices are one service tier's catalog rates; nil means the catalog
// does not state that rate.
type TierPrices struct {
	Prompt     *float64
	Completion *float64
	Cache      *float64
	CacheWrite *float64
}

// ModelPrice is one model's normalized catalog entry in USD per 1M tokens.
// Optional rates are nil when the catalog does not state them.
type ModelPrice struct {
	// Key identifies the catalog entry (LiteLLM key or models.dev
	// "provider/model").
	Key          string
	Prompt       float64
	Completion   float64
	Cache        *float64
	CacheWrite   *float64
	CacheWrite1h *float64
	Priority     TierPrices
	Flex         TierPrices
	// HasLongContextRates reports that the catalog also lists rates above a
	// context threshold (for example above 272K tokens), which Cost Rates do
	// not model: long-context requests are priced at these base rates.
	HasLongContextRates bool
}

// Catalog is a parsed source.
type Catalog struct {
	Source    Source
	FetchedAt time.Time
	byModel   map[string]ModelPrice
	byLower   map[string]ModelPrice
}

func newCatalog(source Source, fetchedAt time.Time) *Catalog {
	return &Catalog{Source: source, FetchedAt: fetchedAt, byModel: map[string]ModelPrice{}, byLower: map[string]ModelPrice{}}
}

func (c *Catalog) add(model string, price ModelPrice) {
	c.byModel[model] = price
	lower := strings.ToLower(model)
	if _, exists := c.byLower[lower]; !exists {
		c.byLower[lower] = price
	}
}

// Lookup finds a model by exact id, then case-insensitively (exact reports
// which). It does not strip suffixes or guess families: an unmatched model
// stays unmatched.
func (c *Catalog) Lookup(model string) (price ModelPrice, found bool, exact bool) {
	model = strings.TrimSpace(model)
	if price, ok := c.byModel[model]; ok {
		return price, true, true
	}
	price, ok := c.byLower[strings.ToLower(model)]
	return price, ok, false
}

// Len reports how many models the catalog holds.
func (c *Catalog) Len() int {
	return len(c.byModel)
}

// Fetcher downloads catalogs over HTTPS and keeps each source for
// catalogCacheTTL; concurrent requests for one source share a download.
type Fetcher struct {
	client *http.Client
	urls   map[Source]string
	now    func() time.Time

	mu     sync.Mutex
	cached map[Source]*Catalog
}

// NewFetcher returns a Fetcher for the public catalog URLs.
func NewFetcher() *Fetcher {
	return &Fetcher{
		client: &http.Client{Timeout: defaultFetchTimeout},
		urls:   map[Source]string{SourceLiteLLM: liteLLMCatalogURL, SourceModelsDev: modelsDevCatalogURL},
		now:    time.Now,
		cached: map[Source]*Catalog{},
	}
}

// Fetch returns a cached catalog younger than catalogCacheTTL, or downloads
// and parses the source.
func (f *Fetcher) Fetch(ctx context.Context, source Source) (*Catalog, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if catalog, ok := f.cached[source]; ok && f.now().Sub(catalog.FetchedAt) < catalogCacheTTL {
		return catalog, nil
	}
	catalog, err := f.download(ctx, source)
	if err != nil {
		return nil, err
	}
	f.cached[source] = catalog
	return catalog, nil
}

func (f *Fetcher) download(ctx context.Context, source Source) (*Catalog, error) {
	url, ok := f.urls[source]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownSource, source)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build %s catalog request: %w", source, err)
	}
	request.Header.Set("Accept", "application/json")
	response, err := f.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch %s catalog: %w", source, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s catalog: unexpected status %d", source, response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxCatalogBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s catalog: %w", source, err)
	}
	if len(body) > maxCatalogBytes {
		return nil, fmt.Errorf("read %s catalog: %w", source, errCatalogTooBig)
	}
	fetchedAt := f.now().UTC()
	switch source {
	case SourceLiteLLM:
		return ParseLiteLLM(body, fetchedAt)
	case SourceModelsDev:
		return ParseModelsDev(body, fetchedAt)
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownSource, source)
	}
}

// roundRate removes binary float noise from per-token to per-1M conversion
// (1.25e-06 * 1e6 = 1.2499999999999998) while keeping sub-cent precision.
func roundRate(value float64) float64 {
	return math.Round(value*1e9) / 1e9
}

func validRate(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0
}

// pricedEntry rejects entries whose prompt and completion rates are both
// zero: catalogs use zeros as placeholders, and applying them would record
// the model as free.
func pricedEntry(prompt float64, completion float64) bool {
	return prompt > 0 || completion > 0
}
