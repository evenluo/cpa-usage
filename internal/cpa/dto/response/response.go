package response

import (
	"encoding/json"
	"time"

	"cpa-usage/internal/cpa/dto/authfiles"
	"cpa-usage/internal/cpa/dto/externalkeys"
	"cpa-usage/internal/cpa/dto/models"
	"cpa-usage/internal/cpa/dto/providerconfig"
)

// ExternalAPIKeysResult 是 FetchExternalAPIKeys 返回的 HTTP 包装，保留状态码、原始响应体和解析后的 DTO。
type ExternalAPIKeysResult struct {
	StatusCode int
	Body       []byte
	Payload    externalkeys.ExternalAPIKeysResponse
}

// ModelsResult 是 FetchModels 返回的 HTTP 包装，保留状态码、原始响应体和解析后的 DTO。
type ModelsResult struct {
	StatusCode int
	Body       []byte
	Payload    models.ModelsResponse
}

type AuthFileModelsResult struct {
	Payload models.AuthFileModelsResponse
}

type StaticModelDefinitionsResult struct {
	Payload models.StaticModelDefinitionsResponse
}

// AuthFilesResult 是 FetchAuthFiles 返回的 HTTP 包装，保留状态码、原始响应体和解析后的 DTO。
type AuthFilesResult struct {
	StatusCode int
	Body       []byte
	Payload    authfiles.AuthFilesResponse
}

// UsageQueueResult 是 FetchUsageQueue 返回的 HTTP 包装，payload 保留为 raw JSON 供 Redis usage 解码流程处理。
type UsageQueueResult struct {
	StatusCode int
	Body       []byte
	Payload    []json.RawMessage
}

// ProviderKeyConfigResult 是 provider API key 管理接口返回的 HTTP 包装，payload 是兼容归一化后的 provider 配置。
type ProviderKeyConfigResult struct {
	StatusCode int
	Body       []byte
	Payload    []providerconfig.ProviderKeyConfig
}

// OpenAICompatibilityResult 是 openai-compatibility 管理接口返回的 HTTP 包装，payload 是兼容归一化后的 provider 配置。
type OpenAICompatibilityResult struct {
	StatusCode int
	Body       []byte
	Payload    []providerconfig.OpenAICompatibilityConfig
}

// InFlightRequestsResult 是 CPA /v8/management/observability/requests/in-flight 的包装；
// Supported=false 表示该 CPA 版本没有此路由，Payload 不代表零并发。
type InFlightRequestsResult struct {
	StatusCode int
	Supported  bool
	Payload    InFlightRequestsPayload
}

// InFlightRequestsPayload 只包含计数：CPA 不返回请求体、客户端地址或凭据标识。
type InFlightRequestsPayload struct {
	InFlight        int64            `json:"in_flight"`
	OldestStartedAt *time.Time       `json:"oldest_started_at,omitempty"`
	ByProvider      map[string]int64 `json:"by_provider"`
}
