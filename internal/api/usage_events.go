package api

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"cpa-usage/internal/entities"
	"cpa-usage/internal/redact"
	repodto "cpa-usage/internal/repository/dto"
	"cpa-usage/internal/service"

	"github.com/gin-gonic/gin"
)

type usageEventsResponse struct {
	Events     []usageEventPayload `json:"events"`
	WindowEnd  string              `json:"window_end,omitempty"`
	TotalCount int64               `json:"total_count"`
	Page       int                 `json:"page"`
	PageSize   int                 `json:"page_size"`
	TotalPages int                 `json:"total_pages"`
}

type usageSourceFilterOption struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	DisplayName string `json:"displayName"`
}

type usageEventFilterOptionsResponse struct {
	Models  []string                  `json:"models"`
	Sources []usageSourceFilterOption `json:"sources"`
}

type usageEventPayload struct {
	ID              uint                     `json:"id,omitempty"`
	Timestamp       string                   `json:"timestamp"`
	Model           string                   `json:"model"`
	ModelAlias      string                   `json:"model_alias,omitempty"`
	Endpoint        string                   `json:"endpoint,omitempty"`
	RequestID       string                   `json:"request_id,omitempty"`
	Source          string                   `json:"source"`
	SourceRaw       string                   `json:"source_raw,omitempty"`
	SourceType      string                   `json:"source_type,omitempty"`
	AuthIndex       string                   `json:"auth_index,omitempty"`
	APIKeyAlias     string                   `json:"api_key_alias,omitempty"`
	APIKeyDisplay   string                   `json:"api_key_display,omitempty"`
	IsDelete        bool                     `json:"isDelete,omitempty"`
	Failed          bool                     `json:"failed"`
	StatusCode      *int                     `json:"status_code,omitempty"`
	ExecutorType    string                   `json:"executor_type,omitempty"`
	ReasoningEffort string                   `json:"reasoning_effort,omitempty"`
	LatencyMS       int64                    `json:"latency_ms"`
	TTFTMS          *int64                   `json:"ttft_ms"`
	AttemptFacts    usageAttemptFactsPayload `json:"attempt_facts"`
}

const usageEventsCSVExportLimit = 5_000

var usageEventsCSVHeader = []string{
	"timestamp_utc",
	"account",
	"api_key_alias",
	"api_key_traceability",
	"actual_model",
	"observed_model_alias",
	"endpoint",
	"request_id",
	"result",
	"status_code",
	"latency_ms",
	"ttft_ms",
	"output_tps",
	"end_to_end_output_tps",
	"canonical_input_tokens",
	"canonical_output_tokens",
	"canonical_reasoning_tokens",
	"canonical_cache_read_tokens",
	"canonical_cache_write_tokens",
	"canonical_unclassified_tokens",
	"canonical_total_tokens",
	"upstream_response_model",
	"effective_service_tier",
	"upstream_service_tier",
	"cache_write_5m_tokens",
	"cache_write_1h_tokens",
	"upstream_cost_usd",
	"upstream_cost_is_byok",
	"upstream_inference_cost_usd",
}

type usageAttemptFactsPayload struct {
	Generate             *bool                            `json:"generate"`
	Stream               *bool                            `json:"stream"`
	RequestServiceTier   *string                          `json:"request_service_tier"`
	ResponseServiceTier  *string                          `json:"response_service_tier"`
	EffectiveServiceTier *string                          `json:"effective_service_tier"`
	UpstreamServiceTier  *string                          `json:"upstream_service_tier"`
	ResponseModel        *string                          `json:"response_model"`
	UpstreamCost         *usageAttemptUpstreamCostPayload `json:"upstream_cost"`
	OutputTPS            *float64                         `json:"output_tps"`
	EndToEndOutputTPS    *float64                         `json:"end_to_end_output_tps"`
	Accounting           usageAttemptAccountingPayload    `json:"accounting"`
}

type usageAttemptAccountingPayload struct {
	State              string                    `json:"state"`
	Quality            *string                   `json:"quality"`
	TotalTokens        *int64                    `json:"total_tokens"`
	Input              usageAttemptInputPayload  `json:"input"`
	Output             usageAttemptOutputPayload `json:"output"`
	UnclassifiedTokens *int64                    `json:"unclassified_tokens"`
}

type usageAttemptInputPayload struct {
	TotalTokens        *int64 `json:"total_tokens"`
	UncachedTokens     *int64 `json:"uncached_tokens"`
	CacheReadTokens    *int64 `json:"cache_read_tokens"`
	CacheWriteTokens   *int64 `json:"cache_write_tokens"`
	CacheWrite5mTokens *int64 `json:"cache_write_5m_tokens"`
	CacheWrite1hTokens *int64 `json:"cache_write_1h_tokens"`
}

type usageAttemptUpstreamCostPayload struct {
	CostUSD                  *float64 `json:"cost_usd"`
	IsBYOK                   *bool    `json:"is_byok"`
	UpstreamInferenceCostUSD *float64 `json:"upstream_inference_cost_usd"`
}

type usageAttemptOutputPayload struct {
	TotalTokens        *int64 `json:"total_tokens"`
	NonReasoningTokens *int64 `json:"non_reasoning_tokens"`
	ReasoningTokens    *int64 `json:"reasoning_tokens"`
}

func registerUsageEventsRoute(
	router gin.IRoutes,
	usageProvider UsageProvider,
	usageIdentityProvider UsageIdentityProvider,
	keyAliasProvider service.KeyAliasProvider,
) {
	router.GET("/usage/events/filters/models", func(c *gin.Context) {
		filter, err := parseUsageTimeFilterQuery(c.Request, time.Now().UTC())
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		models, err := loadUsageEventModelFilterOptions(c, usageProvider, filter.repositoryScope())
		if err != nil {
			writeInternalError(c, "list usage event model filter options failed", err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"models": models})
	})

	router.GET("/usage/events/filters/sources", func(c *gin.Context) {
		sources, err := loadUsageEventSourceFilterOptions(c, usageIdentityProvider)
		if err != nil {
			writeInternalError(c, "list usage event source filter options failed", err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"sources": sources})
	})

	router.GET("/usage/events", func(c *gin.Context) {
		filter, err := parseUsageEventListFilterQuery(c.Request, time.Now().UTC())
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		windowEnd := usageEventResponseWindowEnd(filter)
		if usageProvider == nil {
			page, totalPages := paginationMetadata(0, 1, repodto.DefaultUsageEventsLimit)
			c.JSON(http.StatusOK, usageEventsResponse{Events: []usageEventPayload{}, WindowEnd: windowEnd, Page: page, PageSize: repodto.DefaultUsageEventsLimit, TotalPages: totalPages})
			return
		}
		if err := applyUsageEventsSourceFilter(&filter); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		rows, err := usageProvider.ListUsageEvents(c.Request.Context(), filter.repositoryFilter())
		if err != nil {
			writeInternalError(c, "list usage events failed", err)
			return
		}

		identities, err := loadUsageResolutionData(c, usageIdentityProvider)
		if err != nil {
			writeInternalError(c, "load usage resolution data failed", err)
			return
		}
		resolver := newUsageIdentityResolver(identities)
		apiKeyAliases, err := loadUsageEventAPIKeyAliases(c, keyAliasProvider, rows.Events)
		if err != nil {
			writeInternalError(c, "load usage event api key aliases failed", err)
			return
		}
		page, totalPages := paginationMetadata(rows.TotalCount, rows.Page, rows.PageSize)
		c.JSON(http.StatusOK, usageEventsResponse{
			Events:     buildUsageEventsPayload(rows.Events, resolver, apiKeyAliases),
			WindowEnd:  windowEnd,
			TotalCount: rows.TotalCount,
			Page:       page,
			PageSize:   rows.PageSize,
			TotalPages: totalPages,
		})
	})

	router.GET("/usage/events/export", func(c *gin.Context) {
		filter, err := parseUsageEventExportFilterQuery(c.Request, time.Now().UTC(), usageEventsCSVExportLimit)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if usageProvider == nil {
			body, err := encodeUsageEventsCSV(nil)
			if err != nil {
				writeInternalError(c, "encode usage event export failed", err)
				return
			}
			writeUsageEventsCSV(c, body)
			return
		}

		rows, err := usageProvider.ListUsageEvents(c.Request.Context(), filter.repositoryFilter())
		if err != nil {
			writeInternalError(c, "list usage event export failed", err)
			return
		}
		if rows.TotalCount > usageEventsCSVExportLimit || len(rows.Events) > usageEventsCSVExportLimit {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "request evidence export exceeds the 5000-row limit; narrow the current selection"})
			return
		}

		identities, err := loadUsageResolutionData(c, usageIdentityProvider)
		if err != nil {
			writeInternalError(c, "load usage resolution data for export failed", err)
			return
		}
		apiKeyAliases, err := loadUsageEventAPIKeyAliases(c, keyAliasProvider, rows.Events)
		if err != nil {
			writeInternalError(c, "load usage event aliases for export failed", err)
			return
		}
		body, err := encodeUsageEventsCSV(buildUsageEventsCSVPayload(rows.Events, newUsageIdentityResolver(identities), apiKeyAliases))
		if err != nil {
			writeInternalError(c, "encode usage event export failed", err)
			return
		}
		writeUsageEventsCSV(c, body)
	})
}

func writeUsageEventsCSV(c *gin.Context, body []byte) {
	c.Header("Content-Disposition", `attachment; filename="request-evidence.csv"`)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", body)
}

func encodeUsageEventsCSV(events []usageEventPayload) ([]byte, error) {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	if err := writer.Write(usageEventsCSVHeader); err != nil {
		return nil, err
	}
	for _, event := range events {
		statusCode := ""
		if event.StatusCode != nil {
			statusCode = strconv.Itoa(*event.StatusCode)
		}
		if err := writer.Write([]string{
			safeUsageEventsCSVText(event.Timestamp),
			safeUsageEventsCSVText(event.Source),
			safeUsageEventsCSVText(event.APIKeyAlias),
			safeUsageEventsCSVText(event.APIKeyDisplay),
			safeUsageEventsCSVText(event.Model),
			safeUsageEventsCSVText(event.ModelAlias),
			safeUsageEventsCSVText(event.Endpoint),
			safeUsageEventsCSVText(event.RequestID),
			usageEventsCSVResult(event.Failed),
			statusCode,
			strconv.FormatInt(event.LatencyMS, 10),
			formatUsageEventsCSVInt(event.TTFTMS),
			formatUsageEventsCSVFloat(event.AttemptFacts.OutputTPS),
			formatUsageEventsCSVFloat(event.AttemptFacts.EndToEndOutputTPS),
			formatUsageEventsCSVInt(event.AttemptFacts.Accounting.Input.TotalTokens),
			formatUsageEventsCSVInt(event.AttemptFacts.Accounting.Output.TotalTokens),
			formatUsageEventsCSVInt(event.AttemptFacts.Accounting.Output.ReasoningTokens),
			formatUsageEventsCSVInt(event.AttemptFacts.Accounting.Input.CacheReadTokens),
			formatUsageEventsCSVInt(event.AttemptFacts.Accounting.Input.CacheWriteTokens),
			formatUsageEventsCSVInt(event.AttemptFacts.Accounting.UnclassifiedTokens),
			formatUsageEventsCSVInt(event.AttemptFacts.Accounting.TotalTokens),
			safeUsageEventsCSVOptionalText(event.AttemptFacts.ResponseModel),
			safeUsageEventsCSVOptionalText(event.AttemptFacts.EffectiveServiceTier),
			safeUsageEventsCSVOptionalText(event.AttemptFacts.UpstreamServiceTier),
			formatUsageEventsCSVInt(event.AttemptFacts.Accounting.Input.CacheWrite5mTokens),
			formatUsageEventsCSVInt(event.AttemptFacts.Accounting.Input.CacheWrite1hTokens),
			formatUsageEventsCSVFloat(upstreamCostField(event.AttemptFacts.UpstreamCost, func(c *usageAttemptUpstreamCostPayload) *float64 { return c.CostUSD })),
			formatUsageEventsCSVBool(upstreamCostIsBYOK(event.AttemptFacts.UpstreamCost)),
			formatUsageEventsCSVFloat(upstreamCostField(event.AttemptFacts.UpstreamCost, func(c *usageAttemptUpstreamCostPayload) *float64 { return c.UpstreamInferenceCostUSD })),
		}); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func usageEventsCSVResult(failed bool) string {
	if failed {
		return "failed"
	}
	return "success"
}

func formatUsageEventsCSVInt(value *int64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatInt(*value, 10)
}

func formatUsageEventsCSVFloat(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'f', -1, 64)
}

func formatUsageEventsCSVBool(value *bool) string {
	if value == nil {
		return ""
	}
	return strconv.FormatBool(*value)
}

func safeUsageEventsCSVOptionalText(value *string) string {
	if value == nil {
		return ""
	}
	return safeUsageEventsCSVText(*value)
}

func upstreamCostField(cost *usageAttemptUpstreamCostPayload, field func(*usageAttemptUpstreamCostPayload) *float64) *float64 {
	if cost == nil {
		return nil
	}
	return field(cost)
}

func upstreamCostIsBYOK(cost *usageAttemptUpstreamCostPayload) *bool {
	if cost == nil {
		return nil
	}
	return cost.IsBYOK
}

func safeUsageEventsCSVText(value string) string {
	for _, character := range value {
		if unicode.IsSpace(character) || unicode.IsControl(character) {
			continue
		}
		if strings.ContainsRune("=+-@", character) {
			return "'" + value
		}
		break
	}
	return value
}

func usageEventResponseWindowEnd(filter usageEventListFilter) string {
	if filter.EndTime == nil {
		return ""
	}
	return filter.EndTime.UTC().Format(time.RFC3339Nano)
}

func loadUsageEventAPIKeyAliases(c *gin.Context, keyAliasProvider service.KeyAliasProvider, rows []repodto.UsageEventRecord) (map[string]string, error) {
	result := map[string]string{}
	if keyAliasProvider == nil || len(rows) == 0 {
		return result, nil
	}
	identities := make([]string, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		identity := strings.TrimSpace(row.APIKeyIdentity)
		if identity == "" {
			continue
		}
		if _, ok := seen[identity]; ok {
			continue
		}
		seen[identity] = struct{}{}
		identities = append(identities, identity)
	}
	if len(identities) == 0 {
		return result, nil
	}
	return keyAliasProvider.ListAliasesForAPIKeyIdentities(c.Request.Context(), identities)
}

// Source 下拉提交的是 usage identity，进入仓储前转换成 auth_index 查询。
func applyUsageEventsSourceFilter(filter *usageEventListFilter) error {
	if filter == nil {
		return nil
	}
	source := strings.TrimSpace(filter.Source)
	if source == "" {
		return nil
	}
	filter.AuthIndex = source
	filter.Source = ""
	return nil
}

// 列表结果先按 auth_index 解析展示名，再组装前端需要的事件 payload。
func buildUsageEventsPayload(rows []repodto.UsageEventRecord, resolver usageIdentityResolver, apiKeyAliases map[string]string) []usageEventPayload {
	if len(rows) == 0 {
		return []usageEventPayload{}
	}
	payload := make([]usageEventPayload, 0, len(rows))
	for _, row := range rows {
		identity, matched := resolver.resolveByAuthIndex(row.AuthIndex)
		source, isDelete := usageEventPublicSource(row, identity, matched)
		apiKeyIdentity := strings.TrimSpace(row.APIKeyIdentity)
		payload = append(payload, usageEventPayload{
			ID:              row.ID,
			Timestamp:       row.Timestamp.UTC().Format(time.RFC3339),
			Model:           row.Model,
			ModelAlias:      row.ModelAlias,
			Endpoint:        usageEventPublicEndpoint(row.Endpoint),
			RequestID:       row.RequestID,
			Source:          source,
			SourceType:      identity.Type,
			AuthIndex:       row.AuthIndex,
			APIKeyAlias:     strings.TrimSpace(apiKeyAliases[apiKeyIdentity]),
			APIKeyDisplay:   usageEventAPIKeyDisplay(apiKeyIdentity),
			IsDelete:        isDelete,
			Failed:          row.Failed,
			StatusCode:      row.StatusCode,
			ExecutorType:    row.ExecutorType,
			ReasoningEffort: row.ReasoningEffort,
			LatencyMS:       row.LatencyMS,
			TTFTMS:          row.TTFTMS,
			AttemptFacts:    mapUsageAttemptFactsPayload(row.AttemptFacts),
		})
	}
	return payload
}

// buildUsageEventsCSVPayload retains the established display-safe event
// projection, but does not carry the page-only fallback source/provider label
// into a downloadable artifact when the account identity cannot be resolved.
func buildUsageEventsCSVPayload(rows []repodto.UsageEventRecord, resolver usageIdentityResolver, apiKeyAliases map[string]string) []usageEventPayload {
	payload := buildUsageEventsPayload(rows, resolver, apiKeyAliases)
	for index, row := range rows {
		if _, matched := resolver.resolveByAuthIndex(row.AuthIndex); !matched {
			payload[index].Source = ""
		}
	}
	return payload
}

func mapUsageAttemptFactsPayload(facts repodto.UsageAttemptFacts) usageAttemptFactsPayload {
	var upstreamCost *usageAttemptUpstreamCostPayload
	if facts.UpstreamCost != nil {
		upstreamCost = &usageAttemptUpstreamCostPayload{
			CostUSD:                  facts.UpstreamCost.CostUSD,
			IsBYOK:                   facts.UpstreamCost.IsBYOK,
			UpstreamInferenceCostUSD: facts.UpstreamCost.UpstreamInferenceCostUSD,
		}
	}
	return usageAttemptFactsPayload{
		Generate:             facts.Generate,
		Stream:               facts.Stream,
		RequestServiceTier:   facts.RequestServiceTier,
		ResponseServiceTier:  facts.ResponseServiceTier,
		EffectiveServiceTier: facts.EffectiveServiceTier,
		UpstreamServiceTier:  facts.UpstreamServiceTier,
		ResponseModel:        facts.ResponseModel,
		UpstreamCost:         upstreamCost,
		OutputTPS:            facts.OutputTPS,
		EndToEndOutputTPS:    facts.EndToEndOutputTPS,
		Accounting: usageAttemptAccountingPayload{
			State:       facts.Accounting.State,
			Quality:     facts.Accounting.Quality,
			TotalTokens: facts.Accounting.TotalTokens,
			Input: usageAttemptInputPayload{
				TotalTokens:        facts.Accounting.Input.TotalTokens,
				UncachedTokens:     facts.Accounting.Input.UncachedTokens,
				CacheReadTokens:    facts.Accounting.Input.CacheReadTokens,
				CacheWriteTokens:   facts.Accounting.Input.CacheWriteTokens,
				CacheWrite5mTokens: facts.Accounting.Input.CacheWrite5mTokens,
				CacheWrite1hTokens: facts.Accounting.Input.CacheWrite1hTokens,
			},
			Output: usageAttemptOutputPayload{
				TotalTokens:        facts.Accounting.Output.TotalTokens,
				NonReasoningTokens: facts.Accounting.Output.NonReasoningTokens,
				ReasoningTokens:    facts.Accounting.Output.ReasoningTokens,
			},
			UnclassifiedTokens: facts.Accounting.UnclassifiedTokens,
		},
	}
}

func usageEventPublicEndpoint(endpoint string) string {
	endpoint, _, _ = strings.Cut(strings.TrimSpace(endpoint), "?")
	endpoint, _, _ = strings.Cut(endpoint, "#")
	return endpoint
}

func usageEventAPIKeyDisplay(identity string) string {
	identity = strings.TrimSpace(identity)
	if identity == "" {
		return ""
	}
	return redact.APIKeyDisplayName(identity)
}

func usageEventPublicSource(row repodto.UsageEventRecord, identity resolvedUsageIdentity, matched bool) (string, bool) {
	if matched {
		return identity.DisplayName, false
	}
	isDelete := strings.TrimSpace(row.AuthIndex) != ""
	authType, ok := entities.ParseUsageIdentityAuthType(row.AuthType)
	if !ok {
		// Preserve the existing request-evidence projection for unknown CPA
		// transport values without guessing a UsageIdentityAuthType.
		return strings.TrimSpace(row.Provider), isDelete
	}
	switch authType {
	case entities.UsageIdentityAuthTypeAIProvider:
		return strings.TrimSpace(row.Provider), isDelete
	case entities.UsageIdentityAuthTypeAuthFile:
		return strings.TrimSpace(row.Source), isDelete
	default:
		return strings.TrimSpace(row.Provider), isDelete
	}
}

func loadUsageEventModelFilterOptions(c *gin.Context, usageProvider UsageProvider, scope repodto.UsageTimeScope) ([]string, error) {
	if usageProvider == nil {
		return []string{}, nil
	}
	options, err := usageProvider.ListUsageEventFilterOptions(c.Request.Context(), scope)
	if err != nil {
		return nil, err
	}
	return options.Models, nil
}

func loadUsageEventSourceFilterOptions(c *gin.Context, usageIdentityProvider UsageIdentityProvider) ([]usageSourceFilterOption, error) {
	identities, err := loadUsageResolutionData(c, usageIdentityProvider)
	if err != nil {
		return nil, err
	}
	return buildUsageSourceFilterOptions(identities), nil
}

// Source 筛选项从活跃身份生成，避免把 usage_events.source 当成可选项暴露给页面。
func buildUsageSourceFilterOptions(identities []entities.UsageIdentity) []usageSourceFilterOption {
	if len(identities) == 0 {
		return []usageSourceFilterOption{}
	}
	options := make([]usageSourceFilterOption, 0, len(identities))
	seen := make(map[string]struct{}, len(identities))
	for _, identity := range identities {
		// Source 下拉只展示活跃且有流量的身份，避免已删除身份继续出现在筛选项里。
		if identity.IsDeleted || identity.TotalRequests == 0 {
			continue
		}
		option, ok := usageSourceFilterOptionFromIdentity(identity)
		if !ok {
			continue
		}
		if _, exists := seen[option.Value]; exists {
			continue
		}
		seen[option.Value] = struct{}{}
		options = append(options, option)
	}
	return options
}

func usageSourceFilterOptionFromIdentity(identity entities.UsageIdentity) (usageSourceFilterOption, bool) {
	switch identity.AuthType {
	case entities.UsageIdentityAuthTypeAuthFile, entities.UsageIdentityAuthTypeAIProvider:
		value := strings.TrimSpace(identity.Identity)
		if value == "" {
			return usageSourceFilterOption{}, false
		}
		label := strings.TrimSpace(identity.Name)
		displayName := identity.DisplayName()
		return usageSourceFilterOption{Value: value, Label: label, DisplayName: displayName}, true
	default:
		return usageSourceFilterOption{}, false
	}
}
