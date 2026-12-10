package providerconfig

import (
	"encoding/json"
	"fmt"
)

// ProviderMetadataConfig 是各 AI provider 管理接口配置的聚合视图，不是单个 CPA endpoint 的原始响应 DTO。
type ProviderMetadataConfig struct {
	GeminiAPIKeys       []ProviderKeyConfig         `json:"gemini-api-key"`
	ClaudeAPIKeys       []ProviderKeyConfig         `json:"claude-api-key"`
	CodexAPIKeys        []ProviderKeyConfig         `json:"codex-api-key"`
	VertexAPIKeys       []ProviderKeyConfig         `json:"vertex-api-key"`
	OpenAICompatibility []OpenAICompatibilityConfig `json:"openai-compatibility"`
}

// ProviderKeyConfig 是 gemini/claude/codex/vertex 单个 API key 的归一化视图；BaseURL 由 v8 分组填入，Name 不作为身份显示名。
type ProviderKeyConfig struct {
	APIKey    string
	Prefix    string
	Name      string
	BaseURL   string
	AuthIndex string
}

func (p *ProviderKeyConfig) UnmarshalJSON(data []byte) error {
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("decode provider key config: %w", err)
	}
	p.APIKey = firstString(raw, "apiKey", "api-key", "key")
	p.Prefix = firstString(raw, "prefix")
	p.AuthIndex = firstString(raw, "auth-index", "auth_index", "authIndex")
	return nil
}

// OpenAICompatibilityConfig 是一个 v8 openai-compatibility 分组的归一化视图，由 DecodeV8OpenAICompatibilityGroups 构造。
type OpenAICompatibilityConfig struct {
	Name          string
	Prefix        string
	BaseURL       string
	APIKeyEntries []OpenAIApiKeyEntry
}

// OpenAIApiKeyEntry 是 openai-compatibility 中 api key entry 的兼容归一化视图，支持字符串和对象两种 CPA 返回形态。
type OpenAIApiKeyEntry struct {
	APIKey    string
	AuthIndex string
}

func (e *OpenAIApiKeyEntry) UnmarshalJSON(data []byte) error {
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("decode openai api key entry: %w", err)
	}
	entry, err := decodeOpenAIApiKeyEntry(raw)
	if err != nil {
		return err
	}
	*e = entry
	return nil
}
