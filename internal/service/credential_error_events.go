package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"cpa-usage/internal/entities"
	"cpa-usage/internal/repository"
)

const credentialErrorTokenMaxLength = 64

// cpaCredentialErrorEvent is the subset of CPA's errors-channel payload that is
// persisted. body and status_message are deliberately not decoded.
type cpaCredentialErrorEvent struct {
	Timestamp  time.Time                     `json:"timestamp"`
	Provider   string                        `json:"provider"`
	Model      string                        `json:"model"`
	AuthIndex  string                        `json:"auth_index"`
	StatusCode int                           `json:"status_code"`
	Code       string                        `json:"code"`
	Retryable  bool                          `json:"retryable"`
	AuthStatus cpaCredentialErrorEventStatus `json:"auth_status"`
}

type cpaCredentialErrorEventStatus struct {
	Status         *string                       `json:"status"`
	Disabled       bool                          `json:"disabled"`
	Unavailable    bool                          `json:"unavailable"`
	NextRetryAfter *time.Time                    `json:"next_retry_after"`
	Quota          *cpaCredentialErrorEventQuota `json:"quota"`
	Model          *cpaCredentialErrorEventModel `json:"model"`
}

type cpaCredentialErrorEventQuota struct {
	Exceeded      bool       `json:"exceeded"`
	Reason        string     `json:"reason"`
	NextRecoverAt *time.Time `json:"next_recover_at"`
	BackoffLevel  int        `json:"backoff_level"`
}

type cpaCredentialErrorEventModel struct {
	Name           string                        `json:"name"`
	Status         *string                       `json:"status"`
	Unavailable    bool                          `json:"unavailable"`
	NextRetryAfter *time.Time                    `json:"next_retry_after"`
	Quota          *cpaCredentialErrorEventQuota `json:"quota"`
}

// DecodeCPACredentialErrorEvent projects one CPA errors-channel payload into the
// persisted observation and returns the CPA auth_index it belongs to.
func DecodeCPACredentialErrorEvent(payload string, receivedAt time.Time) (string, entities.CredentialErrorObservation, error) {
	var event cpaCredentialErrorEvent
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		return "", entities.CredentialErrorObservation{}, fmt.Errorf("decode cpa credential error event: %w", err)
	}
	authIndex := strings.TrimSpace(event.AuthIndex)
	if authIndex == "" {
		return "", entities.CredentialErrorObservation{}, fmt.Errorf("decode cpa credential error event: auth_index is missing")
	}
	if event.Timestamp.IsZero() {
		// CPA always stamps events; an unstamped one cannot be ordered against others.
		return "", entities.CredentialErrorObservation{}, fmt.Errorf("decode cpa credential error event: timestamp is missing")
	}
	occurredAt := event.Timestamp.UTC()
	observation := entities.CredentialErrorObservation{
		OccurredAt:     occurredAt,
		ReceivedAt:     receivedAt.UTC(),
		Provider:       strings.TrimSpace(event.Provider),
		Model:          strings.TrimSpace(event.Model),
		StatusCode:     event.StatusCode,
		Code:           boundedCredentialErrorToken(event.Code),
		Retryable:      event.Retryable,
		AuthStatus:     boundedAuthFileStatus(event.AuthStatus.Status),
		Disabled:       event.AuthStatus.Disabled,
		Unavailable:    event.AuthStatus.Unavailable,
		NextRetryAfter: utcTimePointer(event.AuthStatus.NextRetryAfter),
		Quota:          credentialQuotaState(event.AuthStatus.Quota),
	}
	if model := event.AuthStatus.Model; model != nil && strings.TrimSpace(model.Name) != "" {
		observation.ModelState = &entities.CredentialModelErrorState{
			Name:           strings.TrimSpace(model.Name),
			Status:         boundedAuthFileStatus(model.Status),
			Unavailable:    model.Unavailable,
			NextRetryAfter: utcTimePointer(model.NextRetryAfter),
			Quota:          credentialQuotaState(model.Quota),
		}
	}
	return authIndex, observation, nil
}

// RecordCPACredentialErrorEvent persists one errors-channel event on the
// matching usage identities. Events for credentials metadata sync has not seen
// yet are skipped: CPA republishes state on the next failure.
func (s *SyncService) RecordCPACredentialErrorEvent(ctx context.Context, payload string, receivedAt time.Time) error {
	if err := s.validate(syncMetadataOptional); err != nil {
		return err
	}
	authIndex, observation, err := DecodeCPACredentialErrorEvent(payload, receivedAt)
	if err != nil {
		return err
	}
	updated, err := repository.RecordUsageIdentityCredentialError(ctx, s.db, authIndex, observation)
	if err != nil {
		return err
	}
	if updated == 0 {
		slog.Debug("cpa credential error event has no current usage identity", "auth_index", authIndex)
	}
	return nil
}

func credentialQuotaState(quota *cpaCredentialErrorEventQuota) *entities.CredentialQuotaState {
	if quota == nil {
		return nil
	}
	return &entities.CredentialQuotaState{
		Exceeded:      quota.Exceeded,
		Reason:        boundedCredentialErrorToken(quota.Reason),
		NextRecoverAt: utcTimePointer(quota.NextRecoverAt),
		BackoffLevel:  quota.BackoffLevel,
	}
}

// boundedCredentialErrorToken keeps CPA's machine codes (for example
// "credential_quota" or "rate_limit_exceeded") and drops free text, which may
// carry upstream response content.
func boundedCredentialErrorToken(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || len(trimmed) > credentialErrorTokenMaxLength {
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

func utcTimePointer(value *time.Time) *time.Time {
	if value == nil || value.IsZero() {
		return nil
	}
	utc := value.UTC()
	return &utc
}
