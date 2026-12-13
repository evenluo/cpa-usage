package service

import "strings"

// cpaMachineCodeMaxLength bounds the CPA machine codes kept from untrusted
// payloads.
const cpaMachineCodeMaxLength = 64

// boundedCPAMachineCode keeps a CPA machine code (for example
// "credential_quota" or "stream_truncated") and drops free text, which may
// carry upstream response content.
func boundedCPAMachineCode(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || len(trimmed) > cpaMachineCodeMaxLength {
		return ""
	}
	for _, r := range trimmed {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.', r == ':':
		default:
			return ""
		}
	}
	return trimmed
}
