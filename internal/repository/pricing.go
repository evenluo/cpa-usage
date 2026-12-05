package repository

import (
	"cpa-usage/internal/repository/dto"
	"errors"
	"fmt"
	"sort"
	"strings"

	"cpa-usage/internal/entities"
	"gorm.io/gorm"
)

var ErrModelRequired = errors.New("model is required")

func ListUsedModels(db *gorm.DB) ([]string, error) {
	if db == nil {
		return nil, fmt.Errorf("database is nil")
	}

	var modelsList []string
	if err := db.Model(&entities.UsageEvent{}).
		Distinct().
		Where("trim(model) <> ''").
		Order("model asc").
		Pluck("model", &modelsList).Error; err != nil {
		return nil, fmt.Errorf("list used models: %w", err)
	}

	cleaned := make([]string, 0, len(modelsList))
	seen := make(map[string]struct{}, len(modelsList))
	for _, model := range modelsList {
		trimmed := strings.TrimSpace(model)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		cleaned = append(cleaned, trimmed)
	}
	sort.Strings(cleaned)
	return cleaned, nil
}

func ListModelPriceSettings(db *gorm.DB) ([]entities.ModelPriceSetting, error) {
	if db == nil {
		return nil, fmt.Errorf("database is nil")
	}

	var settings []entities.ModelPriceSetting
	if err := db.Order("model asc").Find(&settings).Error; err != nil {
		return nil, fmt.Errorf("list pricing settings: %w", err)
	}
	return settings, nil
}

func UpsertModelPriceSetting(db *gorm.DB, input dto.ModelPriceSettingInput) (*entities.ModelPriceSetting, error) {
	if db == nil {
		return nil, fmt.Errorf("database is nil")
	}

	modelName := strings.TrimSpace(input.Model)
	if modelName == "" {
		return nil, ErrModelRequired
	}

	setting := &entities.ModelPriceSetting{}
	if err := db.Where("model = ?", modelName).First(setting).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			setting = &entities.ModelPriceSetting{Model: modelName}
		} else {
			return nil, fmt.Errorf("load pricing setting: %w", err)
		}
	}

	setting.Model = modelName
	setting.PromptPricePer1M = input.PromptPricePer1M
	setting.CompletionPricePer1M = input.CompletionPricePer1M
	setting.CachePricePer1M = input.CachePricePer1M
	setting.CacheWritePricePer1M = input.CacheWritePricePer1M
	setting.CacheWrite1hPricePer1M = input.CacheWrite1hPricePer1M
	setting.PriorityPromptPricePer1M = input.Priority.PromptPricePer1M
	setting.PriorityCompletionPricePer1M = input.Priority.CompletionPricePer1M
	setting.PriorityCachePricePer1M = input.Priority.CachePricePer1M
	setting.PriorityCacheWritePricePer1M = input.Priority.CacheWritePricePer1M
	setting.FlexPromptPricePer1M = input.Flex.PromptPricePer1M
	setting.FlexCompletionPricePer1M = input.Flex.CompletionPricePer1M
	setting.FlexCachePricePer1M = input.Flex.CachePricePer1M
	setting.FlexCacheWritePricePer1M = input.Flex.CacheWritePricePer1M

	if err := db.Save(setting).Error; err != nil {
		return nil, fmt.Errorf("save pricing setting: %w", err)
	}

	return setting, nil
}

func DeleteModelPriceSetting(db *gorm.DB, model string) error {
	if db == nil {
		return fmt.Errorf("database is nil")
	}
	modelName := strings.TrimSpace(model)
	if modelName == "" {
		return ErrModelRequired
	}
	if err := db.Where("model = ?", modelName).Delete(&entities.ModelPriceSetting{}).Error; err != nil {
		return fmt.Errorf("delete pricing setting: %w", err)
	}
	return nil
}
