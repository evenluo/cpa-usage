package providerconfig

import (
	"encoding/json"
	"fmt"
	"strings"
)

// v8KeyGroup 是 CPA v8 `/v8/management/config/api-keys/<family>` 中单个分组的原始形态：
// base-url 只属于分组，prefix 可以在分组上作为默认值、在 key 上覆盖，auth_index 由 CPA 在读取时注入到 key 上。
type v8KeyGroup struct {
	Name    string            `json:"name"`
	BaseURL string            `json:"base-url"`
	Prefix  string            `json:"prefix"`
	Keys    []json.RawMessage `json:"keys"`
}

// DecodeV8ProviderKeyGroups 把 gemini/claude/codex/vertex 的 v8 分组配置摊平成逐 key 的 ProviderKeyConfig。
// 这些 family 在 CPA 配置中没有逐 key 的 name；v8 分组 name 是配置组织标签（迁移旧配置时会被生成为
// "<family>-N"），不作为身份显示名，以保持与 v0 读取结果一致。
func DecodeV8ProviderKeyGroups(raw json.RawMessage) ([]ProviderKeyConfig, error) {
	groups, err := decodeV8KeyGroups(raw)
	if err != nil {
		return nil, err
	}
	configs := make([]ProviderKeyConfig, 0)
	for groupIndex, group := range groups {
		for keyIndex, rawKey := range group.Keys {
			var key ProviderKeyConfig
			if err := json.Unmarshal(rawKey, &key); err != nil {
				return nil, fmt.Errorf("decode group %d key %d: %w", groupIndex, keyIndex, err)
			}
			key.Name = ""
			key.BaseURL = strings.TrimSpace(group.BaseURL)
			if !v8KeySetsField(rawKey, "prefix") {
				// CPA inherits an omitted (or null) key field from the group; a key
				// that sets prefix, even to "", overrides it.
				key.Prefix = group.Prefix
			}
			configs = append(configs, key)
		}
	}
	return configs, nil
}

// DecodeV8OpenAICompatibilityGroups 把 v8 openai-compatibility 分组转换成 OpenAICompatibilityConfig；
// v8 把 v0 的 api-key-entries 改名为 keys，分组 name/prefix/base-url 语义不变。
func DecodeV8OpenAICompatibilityGroups(raw json.RawMessage) ([]OpenAICompatibilityConfig, error) {
	groups, err := decodeV8KeyGroups(raw)
	if err != nil {
		return nil, err
	}
	configs := make([]OpenAICompatibilityConfig, 0, len(groups))
	for groupIndex, group := range groups {
		config := OpenAICompatibilityConfig{
			Name:    group.Name,
			Prefix:  group.Prefix,
			BaseURL: strings.TrimSpace(group.BaseURL),
		}
		for keyIndex, rawKey := range group.Keys {
			var entry OpenAIApiKeyEntry
			if err := json.Unmarshal(rawKey, &entry); err != nil {
				return nil, fmt.Errorf("decode group %d key %d: %w", groupIndex, keyIndex, err)
			}
			if entry.APIKey == "" {
				continue
			}
			config.APIKeyEntries = append(config.APIKeyEntries, entry)
		}
		configs = append(configs, config)
	}
	return configs, nil
}

func decodeV8KeyGroups(raw json.RawMessage) ([]v8KeyGroup, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var groups []v8KeyGroup
	if err := json.Unmarshal(raw, &groups); err != nil {
		return nil, fmt.Errorf("decode v8 key groups: %w", err)
	}
	return groups, nil
}

func v8KeySetsField(rawKey json.RawMessage, field string) bool {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(rawKey, &fields); err != nil {
		return false
	}
	value, ok := fields[field]
	return ok && strings.TrimSpace(string(value)) != "null"
}
