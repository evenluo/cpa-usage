package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"cpa-usage/internal/cpa"
	"cpa-usage/internal/entities"
)

type RedisQueue interface {
	PopUsage(ctx context.Context) ([]string, error)
}

func DecodeRedisUsageMessage(message string, fallbackTimestamp time.Time) (entities.UsageEvent, json.RawMessage, error) {
	raw := json.RawMessage(message)
	var payload queuedUsageDetail
	if err := json.Unmarshal(raw, &payload); err != nil {
		return entities.UsageEvent{}, nil, fmt.Errorf("decode redis usage message: %w", err)
	}
	if err := validateQueuedAccounting(payload.UsageAccountingFields); err != nil {
		return entities.UsageEvent{}, nil, fmt.Errorf("decode redis usage message: %w", err)
	}
	return payload.toUsageEvent(fallbackTimestamp), raw, nil
}

// replaySafeRedisUsageMessage projects a popped CPA record through the same
// schema used by the decoder before it can enter SQLite. This retains every
// field required for deterministic replay while excluding fail.body,
// response_headers, and arbitrary unknown payload fields.
func replaySafeRedisUsageMessage(message string) (string, error) {
	var payload queuedUsageDetail
	if err := json.Unmarshal([]byte(message), &payload); err != nil {
		return redactedInvalidRedisUsageMessage(message), nil
	}
	if err := validateQueuedAccounting(payload.UsageAccountingFields); err != nil {
		return redactedInvalidRedisUsageMessage(message), nil
	}
	compactQueuedUsageDetail(&payload)
	projected, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode replay-safe redis usage message: %w", err)
	}
	return string(projected), nil
}

func redactedInvalidRedisUsageMessage(message string) string {
	digest := sha256.Sum256([]byte(message))
	// A JSON string is intentionally not decodable as queuedUsageDetail, so the
	// existing decode_failed lifecycle remains the single invalid-row owner.
	marker := fmt.Sprintf("redacted invalid CPA usage message sha256=%x bytes=%d", digest, len(message))
	encoded, _ := json.Marshal(marker)
	return string(encoded)
}

type queuedUsageDetail struct {
	cpa.UsageAccountingFields
	Timestamp       *time.Time       `json:"timestamp,omitempty"`
	LatencyMS       int64            `json:"latency_ms,omitempty"`
	TTFTMS          *int64           `json:"ttft_ms,omitempty"`
	Source          string           `json:"source,omitempty"`
	AuthIndex       string           `json:"auth_index,omitempty"`
	Failed          bool             `json:"failed,omitempty"`
	Fail            *queuedUsageFail `json:"fail,omitempty"`
	Provider        string           `json:"provider,omitempty"`
	ExecutorType    string           `json:"executor_type,omitempty"`
	Model           string           `json:"model,omitempty"`
	Alias           *string          `json:"alias,omitempty"`
	Endpoint        string           `json:"endpoint,omitempty"`
	AuthType        string           `json:"auth_type,omitempty"`
	APIKey          string           `json:"api_key,omitempty"`
	RequestID       string           `json:"request_id,omitempty"`
	ReasoningEffort string           `json:"reasoning_effort,omitempty"`
	ServiceTier     string           `json:"service_tier,omitempty"`
}

type queuedUsageFail struct {
	StatusCode int    `json:"status_code,omitempty"`
	Code       string `json:"code,omitempty"`
}

func compactQueuedUsageDetail(payload *queuedUsageDetail) {
	if payload.Timestamp != nil && payload.Timestamp.IsZero() {
		payload.Timestamp = nil
	}
	if payload.Fail != nil {
		payload.Fail.Code = boundedCPAMachineCode(payload.Fail.Code)
		if payload.Fail.StatusCode == 0 && payload.Fail.Code == "" {
			payload.Fail = nil
		}
	}
	payload.Source = strings.TrimSpace(payload.Source)
	payload.AuthIndex = strings.TrimSpace(payload.AuthIndex)
	payload.Provider = strings.TrimSpace(payload.Provider)
	payload.ExecutorType = strings.TrimSpace(payload.ExecutorType)
	payload.Model = strings.TrimSpace(payload.Model)
	payload.Endpoint = strings.TrimSpace(payload.Endpoint)
	payload.AuthType = strings.TrimSpace(payload.AuthType)
	payload.APIKey = strings.TrimSpace(payload.APIKey)
	payload.RequestID = strings.TrimSpace(payload.RequestID)
	payload.ReasoningEffort = strings.TrimSpace(payload.ReasoningEffort)
	payload.ServiceTier = strings.TrimSpace(payload.ServiceTier)
	payload.Alias = trimRedisOptionalString(payload.Alias)
	payload.ResponseServiceTier = trimRedisOptionalString(payload.ResponseServiceTier)
	payload.EffectiveServiceTier = trimRedisOptionalString(payload.EffectiveServiceTier)
	payload.UpstreamServiceTier = trimRedisOptionalString(payload.UpstreamServiceTier)
	payload.ResponseModel = trimRedisOptionalString(payload.ResponseModel)
	if payload.Tokens != nil && payload.Tokens.CacheCreation5mTokens == nil && payload.Tokens.CacheCreation1hTokens == nil {
		payload.Tokens = nil
	}
	if payload.CostDetails != nil && *payload.CostDetails == (cpa.UsageCostDetails{}) {
		payload.CostDetails = nil
	}
}

func normalizeRedisAuthType(value string) string {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "api_key" {
		trimmed = entities.UsageIdentityAuthTypeNameAPIKey
	}
	authType, ok := entities.ParseUsageIdentityAuthType(trimmed)
	if !ok {
		// UsageEvent keeps unknown CPA transport values losslessly. Identity read
		// projections parse and explicitly exclude values they do not own.
		return trimmed
	}
	canonical, _ := authType.CanonicalName()
	return canonical
}

func trimRedisOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func (d queuedUsageDetail) toUsageEvent(fallbackTimestamp time.Time) entities.UsageEvent {
	apiGroupKey := firstNonEmpty(d.APIKey, d.Provider, d.Endpoint, "unknown")
	model := firstNonEmpty(d.Model, "unknown")
	timestamp := fallbackTimestamp.UTC()
	if d.Timestamp != nil && !d.Timestamp.IsZero() {
		timestamp = d.Timestamp.UTC()
	}
	source := strings.TrimSpace(d.Source)
	authIndex := strings.TrimSpace(d.AuthIndex)
	return entities.UsageEvent{
		UsageAccounting:          queuedAccountingFacts(d.UsageAccountingFields),
		Generate:                 d.Generate,
		Stream:                   d.Stream,
		ResponseServiceTier:      trimRedisOptionalString(d.ResponseServiceTier),
		UsageUpstreamObservation: queuedUpstreamObservation(d.UsageAccountingFields),
		APIGroupKey:              apiGroupKey,
		Provider:                 strings.TrimSpace(d.Provider),
		Endpoint:                 strings.TrimSpace(d.Endpoint),
		AuthType:                 normalizeRedisAuthType(d.AuthType),
		RequestID:                strings.TrimSpace(d.RequestID),
		Model:                    model,
		ModelAlias:               trimRedisOptionalString(d.Alias),
		Timestamp:                timestamp,
		Source:                   source,
		AuthIndex:                authIndex,
		Failed:                   d.Failed,
		StatusCode:               d.statusCode(),
		FailureCode:              d.failureCode(),
		ExecutorType:             strings.TrimSpace(d.ExecutorType),
		ReasoningEffort:          strings.TrimSpace(d.ReasoningEffort),
		ServiceTier:              strings.TrimSpace(d.ServiceTier),
		LatencyMS:                max(d.LatencyMS, 0),
		TTFTMS:                   d.TTFTMS,
	}
}

func (d queuedUsageDetail) statusCode() int {
	if d.Fail == nil {
		return 0
	}
	return d.Fail.StatusCode
}

// failureCode keeps CPA's fail.code for a failed attempt, empty when CPA sent
// none. Successful attempts carry no failure code.
func (d queuedUsageDetail) failureCode() *string {
	if !d.Failed {
		return nil
	}
	code := ""
	if d.Fail != nil {
		code = boundedCPAMachineCode(d.Fail.Code)
	}
	return &code
}
