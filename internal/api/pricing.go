package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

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

func storedPricingSetting(ctx context.Context, pricingProvider service.PricingProvider, model string) (*float64, *float64, error) {
	settings, err := pricingProvider.ListPricing(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, setting := range settings {
		if strings.TrimSpace(setting.Model) == model {
			return setting.CacheWritePricePer1M, setting.CacheWrite1hPricePer1M, nil
		}
	}
	return nil, nil, nil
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
			response = append(response, pricingEntryResponse{
				Model:                  setting.Model,
				PromptPricePer1M:       setting.PromptPricePer1M,
				CompletionPricePer1M:   setting.CompletionPricePer1M,
				CachePricePer1M:        setting.CachePricePer1M,
				CacheWritePricePer1M:   setting.CacheWritePricePer1M,
				CacheWrite1hPricePer1M: setting.CacheWrite1hPricePer1M,
			})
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

	storedCacheWrite, storedCacheWrite1h := (*float64)(nil), (*float64)(nil)
	if !request.CacheWritePricePer1M.Present || !request.CacheWrite1hPricePer1M.Present {
		var err error
		storedCacheWrite, storedCacheWrite1h, err = storedPricingSetting(c.Request.Context(), pricingProvider, model)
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
		CacheWritePricePer1M:   request.CacheWritePricePer1M.resolve(storedCacheWrite),
		CacheWrite1hPricePer1M: request.CacheWrite1hPricePer1M.resolve(storedCacheWrite1h),
	})
	if err != nil {
		if errors.Is(err, service.ErrModelNotUsed) || errors.Is(err, service.ErrModelRequired) || errors.Is(err, service.ErrPricesMustBeNonNegative) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		writeInternalError(c, "update pricing failed", err)
		return
	}

	c.JSON(http.StatusOK, pricingEntryResponse{
		Model:                  setting.Model,
		PromptPricePer1M:       setting.PromptPricePer1M,
		CompletionPricePer1M:   setting.CompletionPricePer1M,
		CachePricePer1M:        setting.CachePricePer1M,
		CacheWritePricePer1M:   setting.CacheWritePricePer1M,
		CacheWrite1hPricePer1M: setting.CacheWrite1hPricePer1M,
	})
}
