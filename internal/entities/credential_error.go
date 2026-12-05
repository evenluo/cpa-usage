package entities

import "time"

// CredentialErrorObservation is the latest CPA errors-channel event for one
// credential. It keeps CPA's bounded status facts with the event's own time and
// excludes the upstream error body and free-text status messages.
type CredentialErrorObservation struct {
	OccurredAt     time.Time                  `json:"occurred_at"`
	ReceivedAt     time.Time                  `json:"received_at"`
	Provider       string                     `json:"provider,omitempty"`
	Model          string                     `json:"model,omitempty"`
	StatusCode     int                        `json:"status_code,omitempty"`
	Code           string                     `json:"code,omitempty"`
	Retryable      bool                       `json:"retryable,omitempty"`
	AuthStatus     *string                    `json:"auth_status,omitempty"`
	Disabled       bool                       `json:"disabled"`
	Unavailable    bool                       `json:"unavailable"`
	NextRetryAfter *time.Time                 `json:"next_retry_after,omitempty"`
	Quota          *CredentialQuotaState      `json:"quota,omitempty"`
	ModelState     *CredentialModelErrorState `json:"model_state,omitempty"`
}

// CredentialQuotaState is CPA's cooldown view of a credential or model quota.
// NextRecoverAt is CPA's earliest re-admission time, not a provider reset claim.
type CredentialQuotaState struct {
	Exceeded      bool       `json:"exceeded"`
	Reason        string     `json:"reason,omitempty"`
	NextRecoverAt *time.Time `json:"next_recover_at,omitempty"`
	BackoffLevel  int        `json:"backoff_level,omitempty"`
}

// CredentialModelErrorState is CPA's per-model state for the failed model.
type CredentialModelErrorState struct {
	Name           string                `json:"name"`
	Status         *string               `json:"status,omitempty"`
	Unavailable    bool                  `json:"unavailable"`
	NextRetryAfter *time.Time            `json:"next_retry_after,omitempty"`
	Quota          *CredentialQuotaState `json:"quota,omitempty"`
}
