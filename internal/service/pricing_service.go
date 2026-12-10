package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"cpa-usage/internal/cpa/dto/response"
	"cpa-usage/internal/entities"
	"cpa-usage/internal/repository"
	repodto "cpa-usage/internal/repository/dto"
	servicedto "cpa-usage/internal/service/dto"
	"gorm.io/gorm"
)

var (
	ErrModelRequired           = repository.ErrModelRequired
	ErrPricesMustBeNonNegative = errors.New("prices must be non-negative")
	ErrModelNotUsed            = errors.New("model has not been used")
)

type modelNotUsedError struct {
	model string
}

func (e modelNotUsedError) Error() string {
	return fmt.Sprintf("model %q has not been used", e.model)
}

func (e modelNotUsedError) Unwrap() error {
	return ErrModelNotUsed
}

func ModelNotUsedError(model string) error {
	return modelNotUsedError{model: model}
}

type PricingProvider interface {
	ListUsedModels(context.Context) ([]string, error)
	ListPricing(context.Context) ([]entities.ModelPriceSetting, error)
	UpdatePricing(context.Context, servicedto.UpdatePricingInput) (*entities.ModelPriceSetting, error)
	DeletePricing(context.Context, string) error
}

type ModelsFetcher interface {
	FetchModels(context.Context) (*response.ModelsResult, error)
}

type pricingService struct {
	db            *gorm.DB
	modelsFetcher ModelsFetcher
}

func NewPricingService(db *gorm.DB, modelsFetcher ...ModelsFetcher) PricingProvider {
	service := &pricingService{db: db}
	if len(modelsFetcher) > 0 {
		service.modelsFetcher = modelsFetcher[0]
	}
	return service
}

func (s *pricingService) ListUsedModels(ctx context.Context) ([]string, error) {
	return s.effectiveModels(ctx)
}

func (s *pricingService) ListPricing(context.Context) ([]entities.ModelPriceSetting, error) {
	return repository.ListModelPriceSettings(s.db)
}

func (s *pricingService) UpdatePricing(ctx context.Context, input servicedto.UpdatePricingInput) (*entities.ModelPriceSetting, error) {
	modelName := strings.TrimSpace(input.Model)
	if modelName == "" {
		return nil, ErrModelRequired
	}
	if input.PromptPricePer1M < 0 || input.CompletionPricePer1M < 0 || input.CachePricePer1M < 0 ||
		optionalPriceNegative(input.CacheWritePricePer1M) || optionalPriceNegative(input.CacheWrite1hPricePer1M) ||
		serviceTierPricesNegative(input.Priority) || serviceTierPricesNegative(input.Flex) {
		return nil, ErrPricesMustBeNonNegative
	}

	usedModels, err := s.effectiveModels(ctx)
	if err != nil {
		return nil, err
	}
	index := make(map[string]struct{}, len(usedModels))
	for _, model := range usedModels {
		index[model] = struct{}{}
	}
	if _, ok := index[modelName]; !ok {
		sort.Strings(usedModels)
		return nil, ModelNotUsedError(modelName)
	}

	return repository.UpsertModelPriceSetting(s.db, repodto.ModelPriceSettingInput{
		Model:                  modelName,
		PromptPricePer1M:       input.PromptPricePer1M,
		CompletionPricePer1M:   input.CompletionPricePer1M,
		CachePricePer1M:        input.CachePricePer1M,
		CacheWritePricePer1M:   input.CacheWritePricePer1M,
		CacheWrite1hPricePer1M: input.CacheWrite1hPricePer1M,
		Priority:               repodto.ServiceTierPrices(input.Priority),
		Flex:                   repodto.ServiceTierPrices(input.Flex),
	})
}

func optionalPriceNegative(price *float64) bool {
	return price != nil && *price < 0
}

func serviceTierPricesNegative(prices servicedto.ServiceTierPrices) bool {
	return optionalPriceNegative(prices.PromptPricePer1M) || optionalPriceNegative(prices.CompletionPricePer1M) ||
		optionalPriceNegative(prices.CachePricePer1M) || optionalPriceNegative(prices.CacheWritePricePer1M)
}

func (s *pricingService) DeletePricing(_ context.Context, model string) error {
	return repository.DeleteModelPriceSetting(s.db, model)
}

func (s *pricingService) effectiveModels(ctx context.Context) ([]string, error) {
	if s.modelsFetcher == nil {
		return repository.ListUsedModels(s.db)
	}

	result, err := s.modelsFetcher.FetchModels(ctx)
	if err != nil {
		slog.Error("pricing model listing falling back to local usage aggregation", "error", err)
		return repository.ListUsedModels(s.db)
	}

	slog.Debug("pricing model listing using CPA models endpoint")
	return normalizeCPAModels(result), nil
}

func normalizeCPAModels(result *response.ModelsResult) []string {
	if result == nil {
		return []string{}
	}
	seen := make(map[string]struct{}, len(result.Payload.Data))
	models := make([]string, 0, len(result.Payload.Data))
	for _, model := range result.Payload.Data {
		id := strings.TrimSpace(model.ID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		models = append(models, id)
	}
	sort.Strings(models)
	return models
}
