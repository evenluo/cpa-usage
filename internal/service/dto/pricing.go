package dto

import "time"

// UpdatePricingInput 是更新定价的服务层输入。
type UpdatePricingInput struct {
	Model                string
	PromptPricePer1M     float64
	CompletionPricePer1M float64
	CachePricePer1M      float64
	// Optional cache-write rates; nil keeps the prompt (or cache-write) rate.
	CacheWritePricePer1M   *float64
	CacheWrite1hPricePer1M *float64
	// Optional service-tier rates; nil rates keep the standard rates.
	Priority ServiceTierPrices
	Flex     ServiceTierPrices
}

// ServiceTierPrices are the optional per-1M rates of one service tier.
type ServiceTierPrices struct {
	PromptPricePer1M     *float64
	CompletionPricePer1M *float64
	CachePricePer1M      *float64
	CacheWritePricePer1M *float64
}

// Price sync preview statuses.
const (
	PriceSyncStatusNew       = "new"
	PriceSyncStatusChanged   = "changed"
	PriceSyncStatusUnchanged = "unchanged"
	PriceSyncStatusNotFound  = "not_found"
)

// PriceSyncPreview diffs a public price catalog against stored Cost Rates.
// It is read-only: the operator applies chosen rows through UpdatePricing.
type PriceSyncPreview struct {
	Source        string
	FetchedAt     time.Time
	CatalogModels int
	Models        []PriceSyncModel
}

// PriceSyncModel is one model's catalog diff. Proposed starts from the stored
// rates and replaces only the rates the catalog states.
type PriceSyncModel struct {
	Model         string
	Status        string
	CatalogKey    string
	Current       *UpdatePricingInput
	Proposed      *UpdatePricingInput
	ChangedFields []string
	Notes         []string
}
