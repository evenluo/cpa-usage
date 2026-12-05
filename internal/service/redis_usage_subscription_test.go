package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"cpa-usage/internal/entities"
	"cpa-usage/internal/repository"
)

func TestPersistSubscribedRedisUsageSkipsControlFramesAndKeepsReceivedTime(t *testing.T) {
	db := openSyncTestDatabase(t)
	service := NewSyncServiceWithOptions(db, SyncServiceOptions{BaseURL: "https://cpa.example.com"})
	receivedAt := time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC)
	usage := withAccountingV2(t, `{"request_id":"pushed","model":"gpt-5","provider":"codex"}`)

	result, err := service.PersistSubscribedRedisUsage(context.Background(), []string{
		`{"support_refresh":true}`,
		usage,
		`{"refresh":true}`,
		usage,
	}, receivedAt)
	if err != nil || result.Status != "completed" || result.InsertedRows != 2 {
		t.Fatalf("unexpected result=%+v err=%v", result, err)
	}
	var rows []entities.RedisUsageInbox
	if err := db.Order("id").Find(&rows).Error; err != nil {
		t.Fatalf("list inbox rows: %v", err)
	}
	// Identical payloads stay separate attempts (ADR 0009); no content dedupe.
	if len(rows) != 2 || !rows[0].PoppedAt.Equal(receivedAt) || rows[0].Status != repository.RedisUsageInboxStatusPending {
		t.Fatalf("unexpected inbox rows: %+v", rows)
	}

	empty, err := service.PersistSubscribedRedisUsage(context.Background(), []string{`{"support_refresh":true}`}, receivedAt)
	if err != nil || !empty.Empty {
		t.Fatalf("expected control-only batch to be empty, got %+v err=%v", empty, err)
	}
}

func TestDecodeCPACredentialErrorEventKeepsBoundedFactsOnly(t *testing.T) {
	payload := `{"timestamp":"2026-12-05T06:01:02Z","provider":"codex","model":"gpt-5","auth_id":"a.json","auth_index":" idx-1 ",
	"status_code":429,"body":"PRIVATE upstream body","code":"rate_limit_exceeded","retryable":true,
	"auth_status":{"status":"error","status_message":"PRIVATE message","disabled":false,"unavailable":true,
	"next_retry_after":"2026-12-05T06:31:02Z",
	"quota":{"exceeded":true,"reason":"credential_quota","next_recover_at":"2026-12-05T07:00:00Z","backoff_level":2},
	"model":{"name":"gpt-5","status":"error","status_message":"PRIVATE","unavailable":true,"quota":{"exceeded":true,"reason":"free text with spaces"}}}}`
	receivedAt := time.Date(2026, 12, 5, 6, 1, 3, 0, time.UTC)

	authIndex, observation, err := DecodeCPACredentialErrorEvent(payload, receivedAt)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if authIndex != "idx-1" || observation.StatusCode != 429 || observation.Code != "rate_limit_exceeded" || !observation.Retryable {
		t.Fatalf("unexpected observation: %+v", observation)
	}
	if observation.AuthStatus == nil || *observation.AuthStatus != "error" || !observation.Unavailable || observation.NextRetryAfter == nil {
		t.Fatalf("unexpected auth status: %+v", observation)
	}
	if observation.Quota == nil || !observation.Quota.Exceeded || observation.Quota.Reason != "credential_quota" || observation.Quota.BackoffLevel != 2 ||
		!observation.Quota.NextRecoverAt.Equal(time.Date(2026, 12, 5, 7, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected quota: %+v", observation.Quota)
	}
	if observation.ModelState == nil || observation.ModelState.Quota == nil || observation.ModelState.Quota.Reason != "" {
		t.Fatalf("expected free-text model quota reason to be dropped: %+v", observation.ModelState)
	}
	if !observation.ReceivedAt.Equal(receivedAt) || !observation.OccurredAt.Equal(time.Date(2026, 12, 5, 6, 1, 2, 0, time.UTC)) {
		t.Fatalf("unexpected times: %+v", observation)
	}

	if _, _, err := DecodeCPACredentialErrorEvent(`{"timestamp":"2026-12-05T06:01:02Z"}`, receivedAt); err == nil {
		t.Fatal("expected missing auth_index to fail")
	}
}

func TestRecordCPACredentialErrorEventKeepsNewestEventAndSurvivesMetadataSync(t *testing.T) {
	db := openSyncTestDatabase(t)
	identity := entities.UsageIdentity{AuthType: entities.UsageIdentityAuthTypeAuthFile, AuthTypeName: "oauth", Identity: "idx-1", Name: "a.json", Provider: "codex"}
	if err := db.Create(&identity).Error; err != nil {
		t.Fatalf("create identity: %v", err)
	}
	service := NewSyncServiceWithOptions(db, SyncServiceOptions{BaseURL: "https://cpa.example.com"})
	ctx := context.Background()
	event := func(timestamp string, code string) string {
		return `{"timestamp":"` + timestamp + `","auth_index":"idx-1","status_code":429,"code":"` + code + `","body":"PRIVATE","auth_status":{"status":"error","unavailable":true}}`
	}
	now := time.Date(2026, 12, 5, 7, 0, 0, 0, time.UTC)
	if err := service.RecordCPACredentialErrorEvent(ctx, event("2026-12-05T06:05:00Z", "newer"), now); err != nil {
		t.Fatalf("record newer: %v", err)
	}
	if err := service.RecordCPACredentialErrorEvent(ctx, event("2026-12-05T06:00:00Z", "older"), now); err != nil {
		t.Fatalf("record older: %v", err)
	}
	if err := service.RecordCPACredentialErrorEvent(ctx, `{"auth_index":"unknown","timestamp":"2026-12-05T06:00:00Z"}`, now); err != nil {
		t.Fatalf("unknown identity should be skipped, got %v", err)
	}
	// Metadata sync upserts listed columns only and must keep the event.
	if err := repository.ReplaceUsageIdentitiesForAuthType(ctx, db, []entities.UsageIdentity{{
		AuthType: entities.UsageIdentityAuthTypeAuthFile, AuthTypeName: "oauth", Identity: "idx-1", Name: "a.json", Provider: "codex",
	}}, entities.UsageIdentityAuthTypeAuthFile, now); err != nil {
		t.Fatalf("metadata upsert: %v", err)
	}

	var stored entities.UsageIdentity
	if err := db.First(&stored, identity.ID).Error; err != nil {
		t.Fatalf("load identity: %v", err)
	}
	if stored.CredentialError == nil || stored.CredentialError.Code != "newer" {
		t.Fatalf("expected newest event to be retained, got %+v", stored.CredentialError)
	}
	var raw string
	if err := db.Raw(`SELECT credential_error FROM usage_identities WHERE id = ?`, identity.ID).Scan(&raw).Error; err != nil {
		t.Fatalf("read raw column: %v", err)
	}
	if strings.Contains(raw, "PRIVATE") {
		t.Fatalf("error body leaked into storage: %s", raw)
	}
}
