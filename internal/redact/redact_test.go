package redact

import (
	"testing"
)

func TestAPIAliasIsStableAndIdempotent(t *testing.T) {
	raw := "sk-live-secret-value"
	first := APIAlias(raw)
	second := APIAlias(raw)

	if first != second {
		t.Fatalf("expected stable alias, got %q and %q", first, second)
	}
	if first == raw {
		t.Fatalf("expected raw key to be redacted")
	}
	if again := APIAlias(first); again != first {
		t.Fatalf("expected redacted alias to remain unchanged, got %q", again)
	}
}

func TestAPIKeyDisplayNameMasksMiddle(t *testing.T) {
	if got := APIKeyDisplayName("provider-a"); got != "prov**er-a" {
		t.Fatalf("expected masked display name, got %q", got)
	}
	if got := APIKeyDisplayName("abcd"); got != "****" {
		t.Fatalf("expected short key to be fully masked, got %q", got)
	}
}
