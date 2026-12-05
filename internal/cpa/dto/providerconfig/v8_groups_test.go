package providerconfig

import (
	"encoding/json"
	"testing"
)

func TestDecodeV8ProviderKeyGroupsPrefixInheritance(t *testing.T) {
	raw := json.RawMessage(`[{"name":"g","base-url":"https://example.com","prefix":"team","keys":[
		{"api-key":"inherits","auth_index":"a"},
		{"api-key":"explicit-empty","prefix":"","auth-index":"b"},
		{"api-key":"null-inherits","prefix":null,"auth_index":"c"},
		{"api-key":"overrides","prefix":"own","auth_index":"d"}]}]`)
	configs, err := DecodeV8ProviderKeyGroups(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	want := map[string]string{"inherits": "team", "explicit-empty": "", "null-inherits": "team", "overrides": "own"}
	if len(configs) != len(want) {
		t.Fatalf("unexpected configs %#v", configs)
	}
	for _, cfg := range configs {
		if cfg.Prefix != want[cfg.APIKey] || cfg.BaseURL != "https://example.com" || cfg.AuthIndex == "" || cfg.Name != "" {
			t.Fatalf("unexpected config %#v", cfg)
		}
	}
}
