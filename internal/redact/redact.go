package redact

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode/utf8"
)

const apiAliasPrefix = "redacted_api_"

func APIAlias(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "unknown"
	}
	if trimmed == "unknown" || strings.HasPrefix(trimmed, apiAliasPrefix) {
		return trimmed
	}

	sum := sha256.Sum256([]byte(trimmed))
	return apiAliasPrefix + hex.EncodeToString(sum[:])[:12]
}

func APIKeyDisplayName(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed == "unknown" {
		return "unknown"
	}

	runeCount := utf8.RuneCountInString(trimmed)
	if runeCount <= 4 {
		return strings.Repeat("*", runeCount)
	}
	if runeCount <= 8 {
		prefix := []rune(trimmed)[:1]
		suffix := []rune(trimmed)[runeCount-1:]
		return string(prefix) + strings.Repeat("*", runeCount-2) + string(suffix)
	}

	runes := []rune(trimmed)
	prefix := string(runes[:4])
	suffix := string(runes[runeCount-4:])
	return prefix + strings.Repeat("*", runeCount-8) + suffix
}
