package api

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"cpa-usage/internal/pricecatalog"
	"cpa-usage/internal/service"
	servicedto "cpa-usage/internal/service/dto"
	"github.com/gin-gonic/gin"
)

type priceSyncPreviewResponse struct {
	Source        string                 `json:"source"`
	FetchedAt     time.Time              `json:"fetched_at"`
	CatalogModels int                    `json:"catalog_models"`
	Models        []priceSyncModelResult `json:"models"`
}

type priceSyncModelResult struct {
	Model         string                `json:"model"`
	Status        string                `json:"status"`
	CatalogKey    string                `json:"catalog_key"`
	Current       *pricingEntryResponse `json:"current"`
	Proposed      *pricingEntryResponse `json:"proposed"`
	ChangedFields []string              `json:"changed_fields"`
	Notes         []string              `json:"notes"`
}

// registerPriceSyncRoutes exposes a read-only catalog diff. Applying a row
// goes through PUT /pricing, so nothing here writes Cost Rates.
func registerPriceSyncRoutes(router gin.IRoutes, provider service.PriceSyncProvider) {
	router.GET("/pricing/sync/preview", func(c *gin.Context) {
		if provider == nil {
			c.JSON(http.StatusNotImplemented, gin.H{"error": "price sync is not configured"})
			return
		}
		source, err := pricecatalog.ParseSource(c.Query("source"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "source must be litellm or models.dev"})
			return
		}
		preview, err := provider.PreviewPriceSync(c.Request.Context(), source)
		if err != nil {
			if errors.Is(err, pricecatalog.ErrUnknownSource) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "source must be litellm or models.dev"})
				return
			}
			slog.Error("price sync preview failed", "source", source, "error", err)
			c.JSON(http.StatusBadGateway, gin.H{"error": "could not load the " + string(source) + " price catalog"})
			return
		}
		response := priceSyncPreviewResponse{
			Source:        preview.Source,
			FetchedAt:     preview.FetchedAt,
			CatalogModels: preview.CatalogModels,
			Models:        make([]priceSyncModelResult, 0, len(preview.Models)),
		}
		for _, model := range preview.Models {
			response.Models = append(response.Models, priceSyncModelResult{
				Model:         model.Model,
				Status:        model.Status,
				CatalogKey:    model.CatalogKey,
				Current:       pricingEntryFromInput(model.Current),
				Proposed:      pricingEntryFromInput(model.Proposed),
				ChangedFields: nonNilStrings(model.ChangedFields),
				Notes:         nonNilStrings(model.Notes),
			})
		}
		c.JSON(http.StatusOK, response)
	})
}

func pricingEntryFromInput(input *servicedto.UpdatePricingInput) *pricingEntryResponse {
	if input == nil {
		return nil
	}
	return &pricingEntryResponse{
		Model:                  input.Model,
		PromptPricePer1M:       input.PromptPricePer1M,
		CompletionPricePer1M:   input.CompletionPricePer1M,
		CachePricePer1M:        input.CachePricePer1M,
		CacheWritePricePer1M:   input.CacheWritePricePer1M,
		CacheWrite1hPricePer1M: input.CacheWrite1hPricePer1M,
		Priority:               serviceTierPricesPayload(input.Priority),
		Flex:                   serviceTierPricesPayload(input.Flex),
	}
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
