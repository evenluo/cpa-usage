package service

import (
	"strings"
	"testing"
	"time"
)

func TestRedisUsageKeepsCPAFailureCodeOnlyForFailedAttempts(t *testing.T) {
	code := func(value string) *string { return &value }
	for _, test := range []struct {
		name    string
		message string
		want    *string
	}{
		{name: "classified failure", message: `{"failed":true,"fail":{"status_code":502,"body":"PRIVATE_FAIL_BODY","code":" stream_truncated "}}`, want: code("stream_truncated")},
		{name: "code without status", message: `{"failed":true,"fail":{"status_code":0,"body":"PRIVATE_FAIL_BODY","code":"request_scoped"}}`, want: code("request_scoped")},
		{name: "unclassified failure", message: `{"failed":true,"fail":{"status_code":502,"body":"PRIVATE_FAIL_BODY"}}`, want: code("")},
		{name: "free text is not a code", message: `{"failed":true,"fail":{"status_code":400,"code":"PRIVATE quota text: retry later"}}`, want: code("")},
		{name: "success", message: `{"failed":false,"fail":{"status_code":200}}`, want: nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			projected, err := replaySafeRedisUsageMessage(withAccountingV2(t, test.message))
			if err != nil {
				t.Fatalf("project replay-safe message: %v", err)
			}
			if strings.Contains(projected, "PRIVATE") {
				t.Fatalf("replay-safe projection kept failure free text: %s", projected)
			}
			event, _, err := DecodeRedisUsageMessage(projected, time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC))
			if err != nil {
				t.Fatalf("decode projected message: %v", err)
			}
			switch {
			case test.want == nil && event.FailureCode != nil:
				t.Fatalf("FailureCode = %q, want nil", *event.FailureCode)
			case test.want != nil && (event.FailureCode == nil || *event.FailureCode != *test.want):
				t.Fatalf("FailureCode = %v, want %q (projection %s)", event.FailureCode, *test.want, projected)
			}
		})
	}
}
