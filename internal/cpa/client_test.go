package cpa

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cpa-usage/internal/cpa/dto/apicall"
	"cpa-usage/internal/cpa/dto/response"
)

func TestFetchExternalAPIKeysSendsBearerTokenAndParsesExternalKeys(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cpaManagementClientAPIKeysEndpoint {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer management-secret" {
			t.Fatalf("expected management Authorization header, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`["", "   ", "normal-api-key"]`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	result, err := client.FetchExternalAPIKeys(context.Background())
	if err != nil {
		t.Fatalf("FetchExternalAPIKeys returned error: %v", err)
	}
	if result.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", result.StatusCode)
	}
	if string(result.Body) != `["", "   ", "normal-api-key"]` {
		t.Fatalf("unexpected body: %s", string(result.Body))
	}
	if len(result.Payload.ExternalAPIKeys) != 3 || result.Payload.ExternalAPIKeys[2] != "normal-api-key" {
		t.Fatalf("unexpected external API keys payload: %#v", result.Payload)
	}
}

func TestFetchAuthFilesParsesCodexV8State(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v8/management/credentials" {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer management-secret" {
			t.Fatalf("expected management Authorization header, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"files":[{"auth_index":"codex-auth","type":"codex","requires_sign_in":true,"renewal_state":"expired_sign_in_required","recovery_stage":"sign_in_required","access_token_expires_at":"2026-10-29T10:00:00Z","next_refresh_after":"2026-10-29T11:00:00Z","next_action":"sign_in","recovery_hint":"Re-authenticate this account on this proxy instance via OAuth login.","refresh_error":{"code":"invalid_grant","message":"provider response must not be retained","http_status":400},"id_token":{"chatgpt_account_id":"acct_123","chatgpt_subscription_active_start":"2026-05-01T00:00:00Z","chatgpt_subscription_active_until":"2026-06-01T00:00:00Z","plan_type":"team"}}]}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	result, err := client.FetchAuthFiles(context.Background())
	if err != nil {
		t.Fatalf("FetchAuthFiles returned error: %v", err)
	}
	if len(result.Payload.Files) != 1 {
		t.Fatalf("expected one auth file, got %#v", result.Payload.Files)
	}
	file := result.Payload.Files[0]
	if file.IDToken == nil {
		t.Fatalf("expected id_token to decode, got %+v", file)
	}
	if file.IDToken.AccountID == nil || *file.IDToken.AccountID != "acct_123" {
		t.Fatalf("expected account id to decode, got %+v", file.IDToken)
	}
	if file.IDToken.ActiveStart == nil || !file.IDToken.ActiveStart.Equal(time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected active start to decode, got %+v", file.IDToken.ActiveStart)
	}
	if file.IDToken.ActiveUntil == nil || !file.IDToken.ActiveUntil.Equal(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected active until to decode, got %+v", file.IDToken.ActiveUntil)
	}
	if file.IDToken.PlanType == nil || *file.IDToken.PlanType != "team" {
		t.Fatalf("expected plan type to decode, got %+v", file.IDToken.PlanType)
	}
	if file.RequiresSignIn == nil || !*file.RequiresSignIn || file.RenewalState == nil || *file.RenewalState != "expired_sign_in_required" || file.RecoveryStage == nil || *file.RecoveryStage != "sign_in_required" {
		t.Fatalf("expected v8 sign-in state, got %+v", file)
	}
	if file.AccessTokenExpiresAt == nil || !file.AccessTokenExpiresAt.Equal(time.Date(2026, 10, 29, 10, 0, 0, 0, time.UTC)) || file.NextRefreshAfter == nil || !file.NextRefreshAfter.Equal(time.Date(2026, 10, 29, 11, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected v8 renewal timestamps, got %+v", file)
	}
	if file.NextAction == nil || *file.NextAction != "sign_in" || file.RecoveryHint == nil || *file.RecoveryHint == "" || file.RefreshError == nil || file.RefreshError.Code != "invalid_grant" || file.RefreshError.HTTPStatus != 400 {
		t.Fatalf("expected allowlisted recovery facts, got %+v", file)
	}
	payload, err := json.Marshal(result.Payload)
	if err != nil {
		t.Fatalf("marshal auth files payload: %v", err)
	}
	if strings.Contains(string(payload), "provider response must not be retained") {
		t.Fatalf("refresh error message must not be retained: %s", payload)
	}
}

func TestCallManagementAPIPostsWrappedRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("expected POST method, got %s", r.Method)
		}
		if r.URL.Path != cpaManagementAPICallEndpoint {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer management-secret" {
			t.Fatalf("expected management Authorization header, got %q", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("expected JSON content type, got %q", got)
		}

		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if body["authIndex"] != "codex-auth" || body["method"] != "GET" || body["url"] != "https://provider.example.com/usage" {
			t.Fatalf("unexpected api-call body: %#v", body)
		}
		header, ok := body["header"].(map[string]any)
		if !ok || header["Chatgpt-Account-Id"] != "acct_123" {
			t.Fatalf("unexpected api-call header body: %#v", body["header"])
		}
		data, ok := body["data"].(map[string]any)
		if !ok || data["project"] != "project-123" {
			t.Fatalf("unexpected api-call data body: %#v", body["data"])
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"statusCode":200,"bodyText":"ok","body":{"remaining":10}}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	result, err := client.CallManagementAPI(context.Background(), apicall.Request{
		AuthIndex: "codex-auth",
		Method:    "GET",
		URL:       "https://provider.example.com/usage",
		Header:    map[string]string{"Chatgpt-Account-Id": "acct_123"},
		Data:      map[string]string{"project": "project-123"},
	})
	if err != nil {
		t.Fatalf("CallManagementAPI returned error: %v", err)
	}
	if result.StatusCode != http.StatusOK || result.BodyText != "ok" || string(result.Body) != `{"remaining":10}` {
		t.Fatalf("unexpected api-call response: %+v", result)
	}
}

func TestCallManagementAPIParsesSnakeCaseResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cpaManagementAPICallEndpoint {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status_code":201,"body_text":"created","body":{"ok":true}}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	result, err := client.CallManagementAPI(context.Background(), apicall.Request{AuthIndex: "kimi-auth", Method: "GET", URL: "https://provider.example.com/usage"})
	if err != nil {
		t.Fatalf("CallManagementAPI returned error: %v", err)
	}
	if result.StatusCode != http.StatusCreated || result.BodyText != "created" || string(result.Body) != `{"ok":true}` {
		t.Fatalf("unexpected snake case api-call response: %+v", result)
	}
}

func TestFetchUsageQueueUsesManagementEndpointAndParsesMessages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cpaManagementUsageQueueEndpoint {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("count"); got != "2" {
			t.Fatalf("expected count=2, got %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer management-secret" {
			t.Fatalf("expected management Authorization header, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"request_id":"req-1"},{"request_id":"req-2"}]`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	result, err := client.FetchUsageQueue(context.Background(), 2)
	if err != nil {
		t.Fatalf("FetchUsageQueue returned error: %v", err)
	}
	if result.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", result.StatusCode)
	}
	if len(result.Payload) != 2 || string(result.Payload[0]) != `{"request_id":"req-1"}` || string(result.Payload[1]) != `{"request_id":"req-2"}` {
		t.Fatalf("unexpected usage queue payload: %#v", result.Payload)
	}
}

func TestFetchUsageQueueRejectsNonPositiveCount(t *testing.T) {
	client := NewClient("https://cpa.example.com", "management-secret", 2*time.Second, false)
	if _, err := client.FetchUsageQueue(context.Background(), 0); err == nil {
		t.Fatal("expected invalid count error")
	}
}

func TestFetchModelsUsesExternalAPIKeyAndParsesOpenAICompatibleResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case cpaManagementClientAPIKeysEndpoint:
			if got := r.Header.Get("Authorization"); got != "Bearer management-secret" {
				t.Fatalf("expected management Authorization header, got %q", got)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`["", "   ", "normal-api-key"]`))
		case cpaModelsEndpoint:
			if got := r.Header.Get("Authorization"); got != "Bearer normal-api-key" {
				t.Fatalf("expected normal API Authorization header, got %q", got)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"claude-sonnet","object":"model","created":123,"owned_by":"anthropic"}]}`))
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	result, err := client.FetchModels(context.Background())
	if err != nil {
		t.Fatalf("FetchModels returned error: %v", err)
	}
	if result.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", result.StatusCode)
	}
	if len(result.Payload.Data) != 1 || result.Payload.Data[0].ID != "claude-sonnet" {
		t.Fatalf("unexpected models payload: %#v", result.Payload)
	}
}

func TestFetchModelsRejectsMissingExternalAPIKeys(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cpaManagementClientAPIKeysEndpoint {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	if _, err := client.FetchModels(context.Background()); err == nil {
		t.Fatal("expected missing external API keys error")
	}
}

func TestFetchModelsDoesNotUseProviderEndpointsWhenCPAExternalAPIKeysAreMissing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case cpaManagementClientAPIKeysEndpoint:
			_, _ = w.Write([]byte(`[]`))
		case cpaManagementProviderKeyGroupsEndpoint + "claude", cpaManagementProviderKeyGroupsEndpoint + "codex", cpaManagementProviderKeyGroupsEndpoint + "openai-compatibility", cpaModelsEndpoint:
			t.Fatalf("FetchModels should not request %s when CPA external API keys are missing", r.URL.Path)
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	if _, err := client.FetchModels(context.Background()); err == nil {
		t.Fatal("expected missing CPA external API keys error")
	}
}

func TestFetchModelsHandlesModelNonSuccessStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case cpaManagementClientAPIKeysEndpoint:
			_, _ = w.Write([]byte(`["normal-api-key"]`))
		case cpaModelsEndpoint:
			http.Error(w, `{"error":"unavailable"}`, http.StatusBadGateway)
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	_, err := client.FetchModels(context.Background())
	if err == nil {
		t.Fatal("expected non-success status error")
	}
	if !strings.Contains(err.Error(), "models") || strings.Contains(err.Error(), "client api keys") {
		t.Fatalf("error must come from the /v1/models response, got %v", err)
	}
}

func TestFetchModelsRejectsRedirectStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case cpaManagementClientAPIKeysEndpoint:
			_, _ = w.Write([]byte(`["normal-api-key"]`))
		case cpaModelsEndpoint:
			w.WriteHeader(http.StatusFound)
			_, _ = w.Write([]byte(`{"object":"list","data":[]}`))
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	_, err := client.FetchModels(context.Background())
	if err == nil {
		t.Fatal("expected redirect status error")
	}
	if !strings.Contains(err.Error(), "models") || strings.Contains(err.Error(), "client api keys") {
		t.Fatalf("error must come from the /v1/models response, got %v", err)
	}
}

func TestFetchModelsRejectsInvalidModelsJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case cpaManagementClientAPIKeysEndpoint:
			_, _ = w.Write([]byte(`["normal-api-key"]`))
		case cpaModelsEndpoint:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`not-json`))
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	_, err := client.FetchModels(context.Background())
	if err == nil {
		t.Fatal("expected invalid json error")
	}
	if !strings.Contains(err.Error(), "models") || strings.Contains(err.Error(), "client api keys") {
		t.Fatalf("error must come from the /v1/models response, got %v", err)
	}
}

func TestProviderMetadataFetchersReadV8GroupedConfig(t *testing.T) {
	tests := []struct {
		name     string
		family   string
		fetch    func(context.Context, *Client) (*response.ProviderKeyConfigResult, error)
		response string
	}{
		{
			name:   "gemini",
			family: "gemini",
			fetch: func(ctx context.Context, client *Client) (*response.ProviderKeyConfigResult, error) {
				return client.FetchGeminiAPIKeys(ctx)
			},
			response: `[{"name":"gemini-1","base-url":"https://generativelanguage.googleapis.com","prefix":"group-prefix","keys":[{"api-key":"gemini-key","auth_index":"gemini-auth-index"},{"api-key":"gemini-key-2","prefix":"key-prefix","auth_index":"gemini-auth-index-2"}]}]`,
		},
		{
			name:   "claude",
			family: "claude",
			fetch: func(ctx context.Context, client *Client) (*response.ProviderKeyConfigResult, error) {
				return client.FetchClaudeAPIKeys(ctx)
			},
			response: `[{"name":"claude-1","base-url":"https://api.anthropic.com","prefix":"group-prefix","keys":[{"api-key":"claude-key","auth_index":"claude-auth-index"},{"api-key":"claude-key-2","prefix":"key-prefix","auth_index":"claude-auth-index-2"}]}]`,
		},
		{
			name:   "codex",
			family: "codex",
			fetch: func(ctx context.Context, client *Client) (*response.ProviderKeyConfigResult, error) {
				return client.FetchCodexAPIKeys(ctx)
			},
			response: `[{"name":"codex-1","base-url":"https://api.openai.com/v1","prefix":"group-prefix","keys":[{"api-key":"codex-key","auth_index":"codex-auth-index"},{"api-key":"codex-key-2","prefix":"key-prefix","auth_index":"codex-auth-index-2"}]}]`,
		},
		{
			name:   "vertex",
			family: "vertex",
			fetch: func(ctx context.Context, client *Client) (*response.ProviderKeyConfigResult, error) {
				return client.FetchVertexAPIKeys(ctx)
			},
			response: `[{"name":"vertex-1","base-url":"https://vertex.example.com","prefix":"group-prefix","keys":[{"api-key":"vertex-key","auth_index":"vertex-auth-index"},{"api-key":"vertex-key-2","prefix":"key-prefix","auth_index":"vertex-auth-index-2"}]}]`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v8/management/config/api-keys/"+tt.family {
					t.Fatalf("unexpected path %q", r.URL.Path)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer management-secret" {
					t.Fatalf("expected management Authorization header, got %q", got)
				}
				_, _ = w.Write([]byte(tt.response))
			}))
			defer server.Close()

			client := NewClient(server.URL, "management-secret", 2*time.Second, false)
			result, err := tt.fetch(context.Background(), client)
			if err != nil {
				t.Fatalf("fetch returned error: %v", err)
			}
			if result.StatusCode != http.StatusOK || len(result.Body) == 0 {
				t.Fatalf("unexpected result metadata: %+v", result)
			}
			if len(result.Payload) != 2 {
				t.Fatalf("expected one config per key, got %#v", result.Payload)
			}
			first, second := result.Payload[0], result.Payload[1]
			if first.APIKey != tt.name+"-key" || first.AuthIndex != tt.name+"-auth-index" || first.Prefix != "group-prefix" || first.BaseURL == "" || first.Name != "" {
				t.Fatalf("unexpected first key config: %#v", first)
			}
			if second.Prefix != "key-prefix" || second.AuthIndex != tt.name+"-auth-index-2" || second.BaseURL != first.BaseURL {
				t.Fatalf("key prefix must override group prefix while inheriting base-url: %#v", second)
			}
		})
	}
}

func TestProviderMetadataFetchersTreatMissingV8ConfigNodeAsEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not_found"}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	gemini, err := client.FetchGeminiAPIKeys(context.Background())
	if err != nil || len(gemini.Payload) != 0 {
		t.Fatalf("missing gemini node should be an empty snapshot, got %#v err=%v", gemini, err)
	}
	openai, err := client.FetchOpenAICompatibility(context.Background())
	if err != nil || len(openai.Payload) != 0 {
		t.Fatalf("missing openai-compatibility node should be an empty snapshot, got %#v err=%v", openai, err)
	}
	keys, err := client.FetchExternalAPIKeys(context.Background())
	if err != nil || len(keys.Payload.ExternalAPIKeys) != 0 {
		t.Fatalf("missing access.api-keys node should be an empty list, got %#v err=%v", keys, err)
	}
}

func TestProviderMetadataFetchersRejectMissingV8Route(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	if _, err := client.FetchGeminiAPIKeys(context.Background()); err == nil {
		t.Fatal("a CPA without the v8 config route must fail instead of reporting empty provider keys")
	}
	if _, err := client.FetchExternalAPIKeys(context.Background()); err == nil {
		t.Fatal("a CPA without the v8 config route must fail instead of reporting no client keys")
	}
}

func TestFetchOpenAICompatibilityReadsV8Groups(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cpaManagementProviderKeyGroupsEndpoint+"openai-compatibility" {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer management-secret" {
			t.Fatalf("expected management Authorization header, got %q", got)
		}
		_, _ = w.Write([]byte(`[{"name":"OpenRouter","prefix":"openrouter","base-url":"https://openrouter.ai/api/v1","keys":[{"api-key":"router-key","auth_index":"router-auth-index"},{"api-key":""}]},{"name":"Keyless","base-url":"https://keyless.example.com","keys":[],"auth_index":"keyless-auth"}]`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	result, err := client.FetchOpenAICompatibility(context.Background())
	if err != nil {
		t.Fatalf("FetchOpenAICompatibility returned error: %v", err)
	}
	if len(result.Payload) != 2 {
		t.Fatalf("unexpected openai compatibility payload: %#v", result.Payload)
	}
	router := result.Payload[0]
	if router.Name != "OpenRouter" || router.Prefix != "openrouter" || router.BaseURL != "https://openrouter.ai/api/v1" || len(router.APIKeyEntries) != 1 || router.APIKeyEntries[0].APIKey != "router-key" || router.APIKeyEntries[0].AuthIndex != "router-auth-index" {
		t.Fatalf("unexpected openrouter group: %#v", router)
	}
	if len(result.Payload[1].APIKeyEntries) != 0 {
		t.Fatalf("keyless group must not produce key entries: %#v", result.Payload[1])
	}
}

func TestFetchInFlightRequestsReportsSupportAndCounts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cpaManagementInFlightEndpoint {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"in_flight":3,"oldest_started_at":"2026-12-05T06:00:00Z","by_provider":{"claude":2,"codex":1}}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	result, err := client.FetchInFlightRequests(context.Background())
	if err != nil {
		t.Fatalf("FetchInFlightRequests returned error: %v", err)
	}
	if !result.Supported || result.Payload.InFlight != 3 || result.Payload.ByProvider["claude"] != 2 || result.Payload.OldestStartedAt == nil {
		t.Fatalf("unexpected in-flight result: %#v", result)
	}
}

func TestFetchInFlightRequestsReportsUnsupportedOnOlderCPA(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	result, err := client.FetchInFlightRequests(context.Background())
	if err != nil {
		t.Fatalf("missing route should not be an error: %v", err)
	}
	if result.Supported {
		t.Fatalf("missing route must be reported as unsupported: %#v", result)
	}
}

func TestFetchServerIDReadsIdentityAndBypassesGuard(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cpaManagementServerIDEndpoint {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set(ServerIDHeader, "other-instance")
		_, _ = w.Write([]byte(`{"server-id":"other-instance"}`))
	}))
	defer server.Close()

	store := &memoryInstanceBindingStore{binding: InstanceBinding{ServerID: "bound-instance"}, found: true}
	guard, err := NewInstanceGuard(context.Background(), store, nil)
	if err != nil {
		t.Fatalf("NewInstanceGuard: %v", err)
	}
	client := NewClient(server.URL, "management-secret", 2*time.Second, false).WithInstanceGuard(guard)
	serverID, supported, err := client.FetchServerID(context.Background())
	if err != nil || !supported || serverID != "other-instance" {
		t.Fatalf("FetchServerID = %q %v %v", serverID, supported, err)
	}
	if guard.Status().State != InstanceStatePending {
		t.Fatalf("FetchServerID must leave the verdict to the guard's caller, got %s", guard.Status().State)
	}
}

func TestGuardedClientRejectsResponsesFromAnotherInstance(t *testing.T) {
	serverID := "bound-instance"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(ServerIDHeader, serverID)
		_, _ = w.Write([]byte(`["client-key"]`))
	}))
	defer server.Close()

	store := &memoryInstanceBindingStore{}
	guard, err := NewInstanceGuard(context.Background(), store, nil)
	if err != nil {
		t.Fatalf("NewInstanceGuard: %v", err)
	}
	client := NewClient(server.URL, "management-secret", 2*time.Second, false).WithInstanceGuard(guard)
	if _, err := client.FetchExternalAPIKeys(context.Background()); err != nil {
		t.Fatalf("first response should bind: %v", err)
	}
	if store.binding.ServerID != "bound-instance" {
		t.Fatalf("first observed server id was not persisted: %#v", store.binding)
	}

	serverID = "other-instance"
	result, err := client.FetchExternalAPIKeys(context.Background())
	if !errors.Is(err, ErrInstanceMismatch) {
		t.Fatalf("expected ErrInstanceMismatch, got %v", err)
	}
	if len(result.Payload.ExternalAPIKeys) != 0 {
		t.Fatalf("a rejected response must not be decoded: %#v", result.Payload)
	}
}

func TestNewClientTLSSkipVerify(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`["test-key"]`))
	}))
	defer server.Close()

	t.Run("fails without skip verify", func(t *testing.T) {
		client := NewClient(server.URL, "management-secret", 2*time.Second, false)
		_, err := client.FetchExternalAPIKeys(context.Background())
		if err == nil {
			t.Fatal("expected TLS certificate error, got nil")
		}
		var unknownAuth x509.UnknownAuthorityError
		if !errors.As(err, &unknownAuth) {
			t.Fatalf("expected x509.UnknownAuthorityError, got: %T: %v", err, err)
		}
	})

	t.Run("succeeds with skip verify", func(t *testing.T) {
		client := NewClient(server.URL, "management-secret", 2*time.Second, true)
		result, err := client.FetchExternalAPIKeys(context.Background())
		if err != nil {
			t.Fatalf("expected success with tlsSkipVerify=true, got error: %v", err)
		}
		if result.StatusCode != http.StatusOK {
			t.Fatalf("expected status 200, got %d", result.StatusCode)
		}
	})
}

func TestFetchAuthFileByAuthIndexFiltersByAuthIndex(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cpaManagementAuthFilesEndpoint {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("auth_index"); got != "codex-auth" {
			t.Fatalf("expected auth_index query codex-auth, got %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer management-secret" {
			t.Fatalf("expected management Authorization header, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"files":[{"auth_index":"codex-auth","name":"codex-user.json","type":"codex","disabled":true}]}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	file, found, err := client.FetchAuthFileByAuthIndex(context.Background(), "codex-auth")
	if err != nil {
		t.Fatalf("FetchAuthFileByAuthIndex returned error: %v", err)
	}
	if !found || file.Name != "codex-user.json" || !file.Disabled {
		t.Fatalf("unexpected auth file: %+v found=%v", file, found)
	}
}

func TestFetchAuthFileModelsUsesResolvedNameAndAllowlistedFixture(t *testing.T) {
	fixture, err := os.ReadFile("testdata/models/auth-file-models.json")
	if err != nil {
		t.Fatalf("read auth-file models fixture: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cpaManagementAuthFileModelsEndpoint {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("name"); got != "codex user.json" {
			t.Fatalf("expected encoded auth file name, got %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer management-secret" {
			t.Fatalf("expected management Authorization header, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	result, err := client.FetchAuthFileModels(context.Background(), " codex user.json ")
	if err != nil {
		t.Fatalf("FetchAuthFileModels returned error: %v", err)
	}
	if len(result.Payload.Models) != 1 || result.Payload.Models[0].ID != "gpt-fixture-exact" || result.Payload.Models[0].DisplayName != "GPT Fixture Exact" {
		t.Fatalf("unexpected registered models payload: %+v", result.Payload)
	}
}

func TestFetchStaticModelDefinitionsPreservesCapabilityPresence(t *testing.T) {
	fixture, err := os.ReadFile("testdata/models/static-model-definitions.json")
	if err != nil {
		t.Fatalf("read static model definitions fixture: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cpaManagementModelDefinitionsEndpoint+"codex" {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	result, err := client.FetchStaticModelDefinitions(context.Background(), " Codex ")
	if err != nil {
		t.Fatalf("FetchStaticModelDefinitions returned error: %v", err)
	}
	if result.Payload.Channel != "codex" || len(result.Payload.Models) != 1 {
		t.Fatalf("unexpected definitions payload: %+v", result.Payload)
	}
	definition := result.Payload.Models[0]
	if definition.ContextLength == nil || *definition.ContextLength != 200000 || definition.Thinking == nil || definition.Thinking.ZeroAllowed == nil || *definition.Thinking.ZeroAllowed {
		t.Fatalf("expected explicit capability values, got %+v", definition)
	}
	marshaled, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal allowlisted model definitions result: %v", err)
	}
	if strings.Contains(string(marshaled), "override_header") || strings.Contains(string(marshaled), "fixture-secret") || strings.Contains(string(marshaled), "unknown_capability") {
		t.Fatalf("unexpected non-allowlisted data retained: %s", marshaled)
	}
}

func TestFetchAuthFileByAuthIndexReturnsNotFoundWhenEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"files":[]}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	_, found, err := client.FetchAuthFileByAuthIndex(context.Background(), "missing-auth")
	if err != nil {
		t.Fatalf("FetchAuthFileByAuthIndex returned error: %v", err)
	}
	if found {
		t.Fatal("expected found=false for empty auth files response")
	}
}

func TestSetAuthFileDisabledPatchesStatusEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Fatalf("expected PATCH method, got %s", r.Method)
		}
		if r.URL.Path != cpaManagementAuthFilesStatusEndpoint {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer management-secret" {
			t.Fatalf("expected management Authorization header, got %q", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("expected JSON content type, got %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if body["name"] != "codex-user.json" || body["disabled"] != true {
			t.Fatalf("unexpected auth file status body: %#v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","disabled":true}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	if err := client.SetAuthFileDisabled(context.Background(), "codex-user.json", true); err != nil {
		t.Fatalf("SetAuthFileDisabled returned error: %v", err)
	}
}

func TestGuardedClientSendsNothingWhileMismatchIsLatched(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set(ServerIDHeader, "other-instance")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	store := &memoryInstanceBindingStore{binding: InstanceBinding{ServerID: "bound-instance"}, found: true}
	guard, err := NewInstanceGuard(context.Background(), store, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = guard.AdmitResponse(context.Background(), "other-instance")
	client := NewClient(server.URL, "management-secret", 2*time.Second, false).WithInstanceGuard(guard)
	if err := client.SetAuthFileDisabled(context.Background(), "codex.json", true); !errors.Is(err, ErrInstanceMismatch) {
		t.Fatalf("expected ErrInstanceMismatch, got %v", err)
	}
	if requests != 0 {
		t.Fatalf("a latched guard must not let a write reach CPA, got %d requests", requests)
	}
}

func TestGuardedClientRejectsMissingNodeFromAnotherInstance(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(ServerIDHeader, "other-instance")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not_found"}`))
	}))
	defer server.Close()

	store := &memoryInstanceBindingStore{binding: InstanceBinding{ServerID: "bound-instance"}, found: true}
	guard, err := NewInstanceGuard(context.Background(), store, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := NewClient(server.URL, "management-secret", 2*time.Second, false).WithInstanceGuard(guard)
	if _, err := client.FetchGeminiAPIKeys(context.Background()); !errors.Is(err, ErrInstanceMismatch) {
		t.Fatalf("another instance's empty node must not replace identities, got %v", err)
	}
}

func TestDisabledManagementIsNotReportedAsOlderCPA(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// CPA in Home mode or with management disabled aborts with an empty 404.
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client := NewClient(server.URL, "management-secret", 2*time.Second, false)
	if _, err := client.FetchInFlightRequests(context.Background()); err == nil {
		t.Fatal("disabled management must be an error, not an unsupported route")
	}
	if _, _, err := client.FetchServerID(context.Background()); err == nil {
		t.Fatal("disabled management must be an error, not an unsupported route")
	}
}
