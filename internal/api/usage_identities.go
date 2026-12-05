package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cpa-usage/internal/entities"
	"cpa-usage/internal/redact"
	"cpa-usage/internal/repository"
	"cpa-usage/internal/service"
	"github.com/gin-gonic/gin"
)

type usageIdentitiesResponse struct {
	Identities []usageIdentityResponse `json:"identities"`
}

type usageIdentitiesPageResponse struct {
	Identities []usageIdentityResponse `json:"identities"`
	TotalCount int64                   `json:"total_count"`
	Page       int                     `json:"page"`
	PageSize   int                     `json:"page_size"`
	TotalPages int                     `json:"total_pages"`
}

type usageAPIKeysPageResponse struct {
	APIKeys    []usageAPIKeyResponse `json:"api_keys"`
	TotalCount int64                 `json:"total_count"`
	Page       int                   `json:"page"`
	PageSize   int                   `json:"page_size"`
	TotalPages int                   `json:"total_pages"`
}

type usageIdentityResponse struct {
	ID                         uint                                   `json:"id"`
	Name                       string                                 `json:"name"`
	DisplayName                string                                 `json:"displayName"`
	Alias                      string                                 `json:"alias"`
	AuthType                   entities.UsageIdentityAuthType         `json:"auth_type"`
	AuthTypeName               string                                 `json:"auth_type_name"`
	Identity                   string                                 `json:"identity"`
	Type                       string                                 `json:"type"`
	Provider                   string                                 `json:"provider"`
	PlanType                   *string                                `json:"plan_type,omitempty"`
	ActiveStart                *time.Time                             `json:"active_start,omitempty"`
	ActiveUntil                *time.Time                             `json:"active_until,omitempty"`
	AuthFileStatus             *string                                `json:"status,omitempty"`
	Unavailable                *bool                                  `json:"unavailable,omitempty"`
	LastRefresh                *time.Time                             `json:"last_refresh,omitempty"`
	NextRetryAfter             *time.Time                             `json:"next_retry_after,omitempty"`
	MetadataObservedAt         *time.Time                             `json:"metadata_observed_at,omitempty"`
	AuthRenewal                *entities.AuthRenewalObservation       `json:"auth_renewal,omitempty"`
	PassiveQuota               *passiveQuotaObservationResponse       `json:"passive_quota,omitempty"`
	PassiveModelQuotas         []passiveModelQuotaObservationResponse `json:"passive_model_quotas,omitempty"`
	CredentialError            *entities.CredentialErrorObservation   `json:"credential_error,omitempty"`
	TotalRequests              int64                                  `json:"total_requests"`
	SuccessCount               int64                                  `json:"success_count"`
	FailureCount               int64                                  `json:"failure_count"`
	InputTokens                int64                                  `json:"input_tokens"`
	OutputTokens               int64                                  `json:"output_tokens"`
	ReasoningTokens            int64                                  `json:"reasoning_tokens"`
	CacheReadTokens            int64                                  `json:"cache_read_tokens"`
	TotalTokens                int64                                  `json:"total_tokens"`
	CanonicalValidAttempts     int64                                  `json:"canonical_valid_attempts"`
	TotalCost                  float64                                `json:"total_cost"`
	CostAvailable              bool                                   `json:"cost_available"`
	LastAggregatedUsageEventID uint                                   `json:"last_aggregated_usage_event_id"`
	FirstUsedAt                *time.Time                             `json:"first_used_at,omitempty"`
	LastUsedAt                 *time.Time                             `json:"last_used_at,omitempty"`
	StatsUpdatedAt             *time.Time                             `json:"stats_updated_at,omitempty"`
	IsDeleted                  bool                                   `json:"is_deleted"`
	Disabled                   bool                                   `json:"disabled"`
	CreatedAt                  time.Time                              `json:"created_at"`
	UpdatedAt                  time.Time                              `json:"updated_at"`
	DeletedAt                  *time.Time                             `json:"deleted_at,omitempty"`
}

type passiveQuotaObservationResponse struct {
	Source      string                        `json:"source"`
	Scope       string                        `json:"scope"`
	ObservedAt  time.Time                     `json:"observed_at"`
	ActiveLimit string                        `json:"active_limit,omitempty"`
	Quota       []entities.PassiveQuotaMetric `json:"quota"`
}

type passiveModelQuotaObservationResponse struct {
	Source      string                        `json:"source"`
	Scope       string                        `json:"scope"`
	Model       string                        `json:"model"`
	ObservedAt  time.Time                     `json:"observed_at"`
	ActiveLimit string                        `json:"active_limit,omitempty"`
	Quota       []entities.PassiveQuotaMetric `json:"quota"`
}

type usageAPIKeyResponse struct {
	ID                     string     `json:"id"`
	Identity               string     `json:"identity"`
	DisplayName            string     `json:"displayName"`
	Alias                  string     `json:"alias"`
	Provider               string     `json:"provider"`
	AuthType               int        `json:"auth_type"`
	AuthTypeName           string     `json:"auth_type_name"`
	TotalRequests          int64      `json:"total_requests"`
	SuccessCount           int64      `json:"success_count"`
	FailureCount           int64      `json:"failure_count"`
	InputTokens            int64      `json:"input_tokens"`
	OutputTokens           int64      `json:"output_tokens"`
	ReasoningTokens        int64      `json:"reasoning_tokens"`
	CacheReadTokens        int64      `json:"cache_read_tokens"`
	TotalTokens            int64      `json:"total_tokens"`
	CanonicalValidAttempts int64      `json:"canonical_valid_attempts"`
	TotalCost              float64    `json:"total_cost"`
	CostAvailable          bool       `json:"cost_available"`
	CostStatus             string     `json:"cost_status"`
	FirstUsedAt            *time.Time `json:"first_used_at,omitempty"`
	LastUsedAt             *time.Time `json:"last_used_at,omitempty"`
}

type usageIdentityAliasResponse struct {
	Alias string `json:"alias"`
}

// UsageIdentityProvider 是 Reference Data 的 CPA Key 读模型与 Request Evidence source 解析
// 共用的 HTTP 层入口 seam；实现由 repository 的 UsageIdentityReader 提供。
type UsageIdentityProvider interface {
	ListActiveUsageIdentities(context.Context) ([]entities.UsageIdentity, error)
	ListActiveUsageIdentitiesPage(context.Context, repository.ListUsageIdentitiesPageRequest) ([]entities.UsageIdentity, int64, error)
}

// AccountStatusProvider 是账户启停写路径的 HTTP 层入口 seam；实现由 service 的 AccountStatusService 提供。
type AccountStatusProvider interface {
	SetIdentityDisabled(context.Context, uint, bool) error
}

func registerUsageIdentityRoutes(router gin.IRoutes, usageIdentityProvider UsageIdentityProvider, keyAliasProvider service.KeyAliasProvider, accountStatusProvider AccountStatusProvider) {
	router.GET("/usage/api-keys/page", func(c *gin.Context) {
		page := positiveQueryInt(c, "page", 1)
		pageSize := positiveQueryInt(c, "page_size", 100)
		if keyAliasProvider == nil {
			responsePage, totalPages := paginationMetadata(0, page, pageSize)
			c.JSON(http.StatusOK, usageAPIKeysPageResponse{APIKeys: []usageAPIKeyResponse{}, Page: responsePage, PageSize: pageSize, TotalPages: totalPages})
			return
		}
		result, err := keyAliasProvider.ListAPIKeyAliasTargetsPage(c.Request.Context(), service.ListAPIKeyAliasTargetsRequest{Page: page, PageSize: pageSize})
		if err != nil {
			writeInternalError(c, "list api key aliases failed", err)
			return
		}
		response := make([]usageAPIKeyResponse, 0, len(result.Items))
		for _, item := range result.Items {
			response = append(response, mapUsageAPIKeyResponse(item))
		}
		responsePage, totalPages := paginationMetadata(result.Total, page, pageSize)
		c.JSON(http.StatusOK, usageAPIKeysPageResponse{
			APIKeys:    response,
			TotalCount: result.Total,
			Page:       responsePage,
			PageSize:   pageSize,
			TotalPages: totalPages,
		})
	})

	router.PUT("/usage/api-keys/:key_id/alias", func(c *gin.Context) {
		keyID := strings.TrimSpace(c.Param("key_id"))
		if keyID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "api key id is required"})
			return
		}
		var request usageIdentityAliasResponse
		if err := c.ShouldBindJSON(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid alias payload"})
			return
		}
		if _, err := repository.NormalizeKeyAlias(request.Alias); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "alias must be 80 characters or fewer"})
			return
		}
		if keyAliasProvider == nil {
			c.JSON(http.StatusOK, usageIdentityAliasResponse{Alias: strings.TrimSpace(request.Alias)})
			return
		}
		alias, err := keyAliasProvider.SetAPIKeyAlias(c.Request.Context(), keyID, request.Alias)
		if err != nil {
			writeKeyAliasError(c, "set api key alias failed", err)
			return
		}
		c.JSON(http.StatusOK, usageIdentityAliasResponse{Alias: alias})
	})

	router.DELETE("/usage/api-keys/:key_id/alias", func(c *gin.Context) {
		keyID := strings.TrimSpace(c.Param("key_id"))
		if keyID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "api key id is required"})
			return
		}
		if keyAliasProvider == nil {
			c.Status(http.StatusNoContent)
			return
		}
		if err := keyAliasProvider.ClearAPIKeyAlias(c.Request.Context(), keyID); err != nil {
			writeKeyAliasError(c, "clear api key alias failed", err)
			return
		}
		c.Status(http.StatusNoContent)
	})

	router.GET("/usage/identities/page", func(c *gin.Context) {
		if usageIdentityProvider == nil {
			page, totalPages := paginationMetadata(0, 1, 10)
			c.JSON(http.StatusOK, usageIdentitiesPageResponse{Identities: []usageIdentityResponse{}, Page: page, PageSize: 10, TotalPages: totalPages})
			return
		}

		// 分页接口专供 Reference Data 的 CPA Key 读模型使用，按 auth_type 在服务端过滤后再分页。
		request, ok := parseUsageIdentitiesPageRequest(c)
		if !ok {
			return
		}
		items, total, err := usageIdentityProvider.ListActiveUsageIdentitiesPage(c.Request.Context(), request)
		if err != nil {
			writeInternalError(c, "list active usage identities page failed", err)
			return
		}

		aliases, err := aliasesForUsageIdentities(c.Request.Context(), keyAliasProvider, items)
		if err != nil {
			writeInternalError(c, "list key aliases failed", err)
			return
		}

		// 复用统一响应映射，保证分页接口和旧列表接口的字段/脱敏规则一致。
		response := make([]usageIdentityResponse, 0, len(items))
		for _, item := range items {
			response = append(response, mapUsageIdentityResponse(item, aliases))
		}
		responsePage, totalPages := paginationMetadata(total, request.Page, request.PageSize)
		c.JSON(http.StatusOK, usageIdentitiesPageResponse{
			Identities: response,
			TotalCount: total,
			Page:       responsePage,
			PageSize:   request.PageSize,
			TotalPages: totalPages,
		})
	})

	router.GET("/usage/identities", func(c *gin.Context) {
		if usageIdentityProvider == nil {
			c.JSON(http.StatusOK, usageIdentitiesResponse{Identities: []usageIdentityResponse{}})
			return
		}

		items, err := usageIdentityProvider.ListActiveUsageIdentities(c.Request.Context())
		if err != nil {
			writeInternalError(c, "list active usage identities failed", err)
			return
		}

		aliases, err := aliasesForUsageIdentities(c.Request.Context(), keyAliasProvider, items)
		if err != nil {
			writeInternalError(c, "list key aliases failed", err)
			return
		}

		response := make([]usageIdentityResponse, 0, len(items))
		for _, item := range items {
			response = append(response, mapUsageIdentityResponse(item, aliases))
		}
		c.JSON(http.StatusOK, usageIdentitiesResponse{Identities: response})
	})

	router.GET("/usage/identities/:id/alias", func(c *gin.Context) {
		if keyAliasProvider == nil {
			c.JSON(http.StatusOK, usageIdentityAliasResponse{})
			return
		}
		id, ok := parseUsageIdentityID(c)
		if !ok {
			return
		}
		alias, err := keyAliasProvider.GetUsageIdentityAlias(c.Request.Context(), id)
		if err != nil {
			writeKeyAliasError(c, "get key alias failed", err)
			return
		}
		c.JSON(http.StatusOK, usageIdentityAliasResponse{Alias: alias})
	})

	router.PUT("/usage/identities/:id/alias", func(c *gin.Context) {
		id, ok := parseUsageIdentityID(c)
		if !ok {
			return
		}
		var request usageIdentityAliasResponse
		if err := c.ShouldBindJSON(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid alias payload"})
			return
		}
		if _, err := repository.NormalizeKeyAlias(request.Alias); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "alias must be 80 characters or fewer"})
			return
		}
		if keyAliasProvider == nil {
			c.JSON(http.StatusOK, usageIdentityAliasResponse{Alias: strings.TrimSpace(request.Alias)})
			return
		}
		alias, err := keyAliasProvider.SetUsageIdentityAlias(c.Request.Context(), id, request.Alias)
		if err != nil {
			writeKeyAliasError(c, "set key alias failed", err)
			return
		}
		c.JSON(http.StatusOK, usageIdentityAliasResponse{Alias: alias})
	})

	router.DELETE("/usage/identities/:id/alias", func(c *gin.Context) {
		if keyAliasProvider == nil {
			c.Status(http.StatusNoContent)
			return
		}
		id, ok := parseUsageIdentityID(c)
		if !ok {
			return
		}
		if err := keyAliasProvider.ClearUsageIdentityAlias(c.Request.Context(), id); err != nil {
			writeKeyAliasError(c, "clear key alias failed", err)
			return
		}
		c.Status(http.StatusNoContent)
	})

	router.PUT("/usage/identities/:id/disabled", func(c *gin.Context) {
		if accountStatusProvider == nil {
			writeInternalError(c, "account status provider is not configured", nil)
			return
		}
		id, ok := parseUsageIdentityID(c)
		if !ok {
			return
		}
		var request usageIdentityDisabledRequest
		if err := c.ShouldBindJSON(&request); err != nil || request.Disabled == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "disabled is required"})
			return
		}
		if err := accountStatusProvider.SetIdentityDisabled(c.Request.Context(), id, *request.Disabled); err != nil {
			writeAccountStatusError(c, err)
			return
		}
		c.JSON(http.StatusOK, usageIdentityDisabledResponse{Disabled: *request.Disabled})
	})
}

type usageIdentityDisabledRequest struct {
	Disabled *bool `json:"disabled"`
}

type usageIdentityDisabledResponse struct {
	Disabled bool `json:"disabled"`
}

func writeAccountStatusError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrAccountStatusRefresh):
		c.JSON(http.StatusBadGateway, gin.H{"error": "Saved, but CPA status is unconfirmed. Trigger Sync."})
	case errors.Is(err, service.ErrUsageIdentityMissing):
		c.JSON(http.StatusNotFound, gin.H{"error": "Account not found"})
	case errors.Is(err, service.ErrIdentityNotAuthFile):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "Only auth-file accounts can be disabled"})
	case errors.Is(err, service.ErrAuthFileNotFoundInCPA):
		c.JSON(http.StatusNotFound, gin.H{"error": "Auth file not found in CPA"})
	default:
		writeInternalError(c, "set account disabled failed", err)
	}
}

func parseUsageIdentitiesPageRequest(c *gin.Context) (repository.ListUsageIdentitiesPageRequest, bool) {
	// page/page_size 做宽松兜底，auth_type 做严格校验，避免前端分区拿到混合数据。
	page := positiveQueryInt(c, "page", 1)
	pageSize := positiveQueryInt(c, "page_size", 10)
	request := repository.ListUsageIdentitiesPageRequest{Page: page, PageSize: pageSize}
	if rawAuthType := c.Query("auth_type"); rawAuthType != "" {
		value, err := strconv.Atoi(rawAuthType)
		authType := entities.UsageIdentityAuthType(value)
		if err != nil || !authType.Valid() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "auth_type must be 1 or 2"})
			return repository.ListUsageIdentitiesPageRequest{}, false
		}
		request.AuthType = &authType
	}
	return request, true
}

func positiveQueryInt(c *gin.Context, key string, fallback int) int {
	value, err := strconv.Atoi(c.Query(key))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func paginationMetadata(total int64, page, pageSize int) (int, int) {
	if total <= 0 {
		return 1, 1
	}
	return page, int((total + int64(pageSize) - 1) / int64(pageSize))
}

func aliasesForUsageIdentities(ctx context.Context, keyAliasProvider service.KeyAliasProvider, items []entities.UsageIdentity) (map[service.UsageIdentityAliasKey]string, error) {
	if keyAliasProvider == nil || len(items) == 0 {
		return map[service.UsageIdentityAliasKey]string{}, nil
	}
	return keyAliasProvider.ListAliasesForUsageIdentities(ctx, items)
}

func parseUsageIdentityID(c *gin.Context) (uint, bool) {
	value, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || value == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "usage identity id must be a positive integer"})
		return 0, false
	}
	return uint(value), true
}

func writeKeyAliasError(c *gin.Context, message string, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidKeyAlias):
		c.JSON(http.StatusBadRequest, gin.H{"error": "alias must be 80 characters or fewer"})
	case errors.Is(err, service.ErrUsageIdentityMissing):
		c.JSON(http.StatusNotFound, gin.H{"error": "Account not found"})
	default:
		writeInternalError(c, message, err)
	}
}

func mapUsageIdentityResponse(item entities.UsageIdentity, aliases map[service.UsageIdentityAliasKey]string) usageIdentityResponse {
	// AI provider 的 identity 是 API Key，只在返回给前端时脱敏，数据库原值不改。
	identity := item.Identity
	if item.AuthType == entities.UsageIdentityAuthTypeAIProvider {
		identity = redact.APIKeyDisplayName(item.Identity)
	}
	alias := aliases[service.UsageIdentityAliasKey{AuthType: item.AuthType, Identity: item.Identity}]
	authTypeName, _ := item.AuthType.CanonicalName()
	passiveQuota, passiveModelQuotas := mapPassiveQuotaObservations(item)

	return usageIdentityResponse{
		ID:                         item.ID,
		Name:                       item.Name,
		DisplayName:                item.DisplayName(),
		Alias:                      alias,
		AuthType:                   item.AuthType,
		AuthTypeName:               authTypeName,
		Identity:                   identity,
		Type:                       item.Type,
		Provider:                   item.Provider,
		PlanType:                   item.PlanType,
		ActiveStart:                item.ActiveStart,
		ActiveUntil:                item.ActiveUntil,
		AuthFileStatus:             item.AuthFileStatus,
		Unavailable:                item.Unavailable,
		LastRefresh:                item.LastRefresh,
		NextRetryAfter:             item.NextRetryAfter,
		MetadataObservedAt:         item.MetadataObservedAt,
		AuthRenewal:                item.AuthRenewal,
		PassiveQuota:               passiveQuota,
		PassiveModelQuotas:         passiveModelQuotas,
		CredentialError:            item.CredentialError,
		TotalRequests:              item.TotalRequests,
		SuccessCount:               item.SuccessCount,
		FailureCount:               item.FailureCount,
		InputTokens:                item.InputTokens,
		OutputTokens:               item.OutputTokens,
		ReasoningTokens:            item.ReasoningTokens,
		CacheReadTokens:            item.CachedTokens,
		TotalTokens:                item.TotalTokens,
		CanonicalValidAttempts:     item.CanonicalValidAttempts,
		TotalCost:                  item.TotalCost,
		CostAvailable:              item.CostAvailable,
		LastAggregatedUsageEventID: item.LastAggregatedUsageEventID,
		FirstUsedAt:                item.FirstUsedAt,
		LastUsedAt:                 item.LastUsedAt,
		StatsUpdatedAt:             item.StatsUpdatedAt,
		IsDeleted:                  item.IsDeleted,
		Disabled:                   item.Disabled,
		CreatedAt:                  item.CreatedAt,
		UpdatedAt:                  item.UpdatedAt,
		DeletedAt:                  item.DeletedAt,
	}
}

func mapPassiveQuotaObservations(item entities.UsageIdentity) (*passiveQuotaObservationResponse, []passiveModelQuotaObservationResponse) {
	if item.AuthType != entities.UsageIdentityAuthTypeAuthFile {
		return nil, nil
	}
	var account *passiveQuotaObservationResponse
	if item.PassiveQuota != nil && !item.PassiveQuota.ObservedAt.IsZero() && (len(item.PassiveQuota.Quota) > 0 || item.PassiveQuota.ActiveLimit != "") {
		quota := item.PassiveQuota.Quota
		if quota == nil {
			quota = []entities.PassiveQuotaMetric{}
		}
		account = &passiveQuotaObservationResponse{
			Source: "cpa_passive", Scope: "account", ObservedAt: item.PassiveQuota.ObservedAt,
			ActiveLimit: item.PassiveQuota.ActiveLimit, Quota: quota,
		}
	}
	models := make([]passiveModelQuotaObservationResponse, 0, len(item.PassiveModelQuotas))
	for _, observation := range item.PassiveModelQuotas {
		if strings.TrimSpace(observation.Model) == "" || observation.ObservedAt.IsZero() || (len(observation.Quota) == 0 && observation.ActiveLimit == "") {
			continue
		}
		quota := observation.Quota
		if quota == nil {
			quota = []entities.PassiveQuotaMetric{}
		}
		models = append(models, passiveModelQuotaObservationResponse{
			Source: "cpa_passive", Scope: "model", Model: observation.Model,
			ObservedAt: observation.ObservedAt, ActiveLimit: observation.ActiveLimit, Quota: quota,
		})
	}
	return account, models
}

func mapUsageAPIKeyResponse(item service.APIKeyAliasTarget) usageAPIKeyResponse {
	displayName := item.Identity
	if strings.TrimSpace(item.Alias) != "" {
		displayName = item.Alias
	}
	authTypeName, _ := entities.UsageIdentityAuthTypeAIProvider.CanonicalName()
	return usageAPIKeyResponse{
		ID:                     item.ID,
		Identity:               item.Identity,
		DisplayName:            displayName,
		Alias:                  item.Alias,
		Provider:               item.Provider,
		AuthType:               int(entities.UsageIdentityAuthTypeAIProvider),
		AuthTypeName:           authTypeName,
		TotalRequests:          item.TotalRequests,
		SuccessCount:           item.SuccessCount,
		FailureCount:           item.FailureCount,
		InputTokens:            item.InputTokens,
		OutputTokens:           item.OutputTokens,
		ReasoningTokens:        item.ReasoningTokens,
		CacheReadTokens:        item.CachedTokens,
		TotalTokens:            item.TotalTokens,
		CanonicalValidAttempts: item.CanonicalValidAttempts,
		TotalCost:              item.TotalCost,
		CostAvailable:          item.CostAvailable,
		CostStatus:             item.CostStatus,
		FirstUsedAt:            item.FirstUsedAt,
		LastUsedAt:             item.LastUsedAt,
	}
}
