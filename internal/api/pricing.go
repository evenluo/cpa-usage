package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"cpa-usage/internal/entities"
	"cpa-usage/internal/service"
	servicedto "cpa-usage/internal/service/dto"
	"github.com/gin-gonic/gin"
)

type usedModelsResponse struct {
	Models []string `json:"models"`
}

type pricingEntryResponse struct {
	Model                string  `json:"model"`
	PromptPricePer1M     float64 `json:"prompt_price_per_1m"`
	CompletionPricePer1M float64 `json:"completion_price_per_1m"`
	CachePricePer1M      float64 `json:"cache_price_per_1m"`
	// Optional; null keeps cache writes at the prompt rate and 1h writes at
	// the cache-write rate.
	CacheWritePricePer1M   *float64 `json:"cache_write_price_per_1m"`
	CacheWrite1hPricePer1M *float64 `json:"cache_write_1h_price_per_1m"`
	// Service-tier rates; each null rate keeps the standard rate.
	Priority serviceTierPricesPayload `json:"priority"`
	Flex     serviceTierPricesPayload `json:"flex"`
}

// serviceTierPricesPayload holds one tier's optional rates. A null cache-write
// rate keeps the standard cache-write rate, then the tier prompt rate.
type serviceTierPricesPayload struct {
	PromptPricePer1M     *float64 `json:"prompt_price_per_1m"`
	CompletionPricePer1M *float64 `json:"completion_price_per_1m"`
	CachePricePer1M      *float64 `json:"cache_price_per_1m"`
	CacheWritePricePer1M *float64 `json:"cache_write_price_per_1m"`
}

type pricingListResponse struct {
	Pricing []pricingEntryResponse `json:"pricing"`
}

type updatePricingRequest struct {
	Model                string  `json:"model"`
	PromptPricePer1M     float64 `json:"prompt_price_per_1m"`
	CompletionPricePer1M float64 `json:"completion_price_per_1m"`
	CachePricePer1M      float64 `json:"cache_price_per_1m"`
	// Optional cache-write rates. An explicit null clears a rate (cache writes
	// then use the prompt rate, 1h writes the cache-write rate); an omitted
	// field keeps the stored rate so clients that predate these fields cannot
	// erase them.
	CacheWritePricePer1M   optionalPriceField `json:"cache_write_price_per_1m"`
	CacheWrite1hPricePer1M optionalPriceField `json:"cache_write_1h_price_per_1m"`
	// Optional tier rates. An omitted tier keeps its stored rates; null clears
	// them; an object replaces all four rates (absent members clear).
	Priority optionalServiceTierPricesField `json:"priority"`
	Flex     optionalServiceTierPricesField `json:"flex"`
}

type optionalServiceTierPricesField struct {
	Present bool
	Value   serviceTierPricesPayload
}

func (f *optionalServiceTierPricesField) UnmarshalJSON(data []byte) error {
	f.Present = true
	f.Value = serviceTierPricesPayload{}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return nil
	}
	return json.Unmarshal(data, &f.Value)
}

func (f optionalServiceTierPricesField) resolve(stored servicedto.ServiceTierPrices) servicedto.ServiceTierPrices {
	if !f.Present {
		return stored
	}
	return servicedto.ServiceTierPrices(f.Value)
}

// optionalPriceField distinguishes an omitted JSON field from an explicit null.
type optionalPriceField struct {
	Present bool
	Value   *float64
}

func (f *optionalPriceField) UnmarshalJSON(data []byte) error {
	f.Present = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		f.Value = nil
		return nil
	}
	var value float64
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	f.Value = &value
	return nil
}

func (f optionalPriceField) resolve(stored *float64) *float64 {
	if f.Present {
		return f.Value
	}
	return stored
}

func storedPricingSetting(ctx context.Context, pricingProvider service.PricingProvider, model string) (*entities.ModelPriceSetting, error) {
	settings, err := pricingProvider.ListPricing(ctx)
	if err != nil {
		return nil, err
	}
	for _, setting := range settings {
		if strings.TrimSpace(setting.Model) == model {
			return &setting, nil
		}
	}
	return &entities.ModelPriceSetting{}, nil
}

func pricingEntryFromSetting(setting entities.ModelPriceSetting) pricingEntryResponse {
	return pricingEntryResponse{
		Model:                  setting.Model,
		PromptPricePer1M:       setting.PromptPricePer1M,
		CompletionPricePer1M:   setting.CompletionPricePer1M,
		CachePricePer1M:        setting.CachePricePer1M,
		CacheWritePricePer1M:   setting.CacheWritePricePer1M,
		CacheWrite1hPricePer1M: setting.CacheWrite1hPricePer1M,
		Priority:               serviceTierPricesPayload(priorityTierPrices(setting)),
		Flex:                   serviceTierPricesPayload(flexTierPrices(setting)),
	}
}

func priorityTierPrices(setting entities.ModelPriceSetting) servicedto.ServiceTierPrices {
	return servicedto.ServiceTierPrices{
		PromptPricePer1M:     setting.PriorityPromptPricePer1M,
		CompletionPricePer1M: setting.PriorityCompletionPricePer1M,
		CachePricePer1M:      setting.PriorityCachePricePer1M,
		CacheWritePricePer1M: setting.PriorityCacheWritePricePer1M,
	}
}

func flexTierPrices(setting entities.ModelPriceSetting) servicedto.ServiceTierPrices {
	return servicedto.ServiceTierPrices{
		PromptPricePer1M:     setting.FlexPromptPricePer1M,
		CompletionPricePer1M: setting.FlexCompletionPricePer1M,
		CachePricePer1M:      setting.FlexCachePricePer1M,
		CacheWritePricePer1M: setting.FlexCacheWritePricePer1M,
	}
}

func registerPricingRoutes(router gin.IRoutes, pricingProvider service.PricingProvider) {
	router.GET("/models/used", func(c *gin.Context) {
		if pricingProvider == nil {
			c.JSON(http.StatusOK, usedModelsResponse{Models: []string{}})
			return
		}

		models, err := pricingProvider.ListUsedModels(c.Request.Context())
		if err != nil {
			writeInternalError(c, "list used models failed", err)
			return
		}

		c.JSON(http.StatusOK, usedModelsResponse{Models: models})
	})

	router.GET("/pricing", func(c *gin.Context) {
		if pricingProvider == nil {
			c.JSON(http.StatusOK, pricingListResponse{Pricing: []pricingEntryResponse{}})
			return
		}

		settings, err := pricingProvider.ListPricing(c.Request.Context())
		if err != nil {
			writeInternalError(c, "list pricing failed", err)
			return
		}

		response := make([]pricingEntryResponse, 0, len(settings))
		for _, setting := range settings {
			response = append(response, pricingEntryFromSetting(setting))
		}
		c.JSON(http.StatusOK, pricingListResponse{Pricing: response})
	})

	router.PUT("/pricing", func(c *gin.Context) {
		updatePricing(c, pricingProvider, "")
	})

	router.PUT("/pricing/:model", func(c *gin.Context) {
		updatePricing(c, pricingProvider, c.Param("model"))
	})

	router.DELETE("/pricing", func(c *gin.Context) {
		if pricingProvider == nil {
			c.JSON(http.StatusNotImplemented, gin.H{"error": "pricing provider is not configured"})
			return
		}
		model := strings.TrimSpace(c.Query("model"))
		if model == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "model is required"})
			return
		}
		if err := pricingProvider.DeletePricing(c.Request.Context(), model); err != nil {
			if errors.Is(err, service.ErrModelRequired) {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			writeInternalError(c, "delete pricing failed", err)
			return
		}
		c.Status(http.StatusNoContent)
	})
}

func updatePricing(c *gin.Context, pricingProvider service.PricingProvider, pathModel string) {
	if pricingProvider == nil {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "pricing provider is not configured"})
		return
	}

	var request updatePricingRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	model := strings.TrimSpace(pathModel)
	if model == "" {
		model = strings.TrimSpace(request.Model)
	}
	if model == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "model is required"})
		return
	}

	stored := &entities.ModelPriceSetting{}
	if !request.CacheWritePricePer1M.Present || !request.CacheWrite1hPricePer1M.Present ||
		!request.Priority.Present || !request.Flex.Present {
		var err error
		stored, err = storedPricingSetting(c.Request.Context(), pricingProvider, model)
		if err != nil {
			writeInternalError(c, "load pricing failed", err)
			return
		}
	}

	setting, err := pricingProvider.UpdatePricing(c.Request.Context(), servicedto.UpdatePricingInput{
		Model:                  model,
		PromptPricePer1M:       request.PromptPricePer1M,
		CompletionPricePer1M:   request.CompletionPricePer1M,
		CachePricePer1M:        request.CachePricePer1M,
		CacheWritePricePer1M:   request.CacheWritePricePer1M.resolve(stored.CacheWritePricePer1M),
		CacheWrite1hPricePer1M: request.CacheWrite1hPricePer1M.resolve(stored.CacheWrite1hPricePer1M),
		Priority:               request.Priority.resolve(priorityTierPrices(*stored)),
		Flex:                   request.Flex.resolve(flexTierPrices(*stored)),
	})
	if err != nil {
		if errors.Is(err, service.ErrModelNotUsed) || errors.Is(err, service.ErrModelRequired) || errors.Is(err, service.ErrPricesMustBeNonNegative) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		writeInternalError(c, "update pricing failed", err)
		return
	}

	c.JSON(http.StatusOK, pricingEntryFromSetting(*setting))
}
