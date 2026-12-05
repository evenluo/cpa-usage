package providerconfig

import "fmt"

func decodeOpenAIApiKeyEntry(raw any) (OpenAIApiKeyEntry, error) {
	switch value := raw.(type) {
	case string:
		return OpenAIApiKeyEntry{APIKey: value}, nil
	case map[string]any:
		return OpenAIApiKeyEntry{
			APIKey:    firstString(value, "api-key", "api_key", "apiKey", "key"),
			AuthIndex: firstString(value, "auth-index", "auth_index", "authIndex"),
		}, nil
	case nil:
		return OpenAIApiKeyEntry{}, nil
	default:
		return OpenAIApiKeyEntry{}, fmt.Errorf("unsupported openai api key entry type %T", raw)
	}
}

func firstString(raw map[string]any, keys ...string) string {
	for _, key := range keys {
		value, ok := raw[key]
		if !ok {
			continue
		}
		if text, ok := value.(string); ok {
			return text
		}
	}
	return ""
}
