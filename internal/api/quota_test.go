package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"cpa-usage/internal/quota"
)

type quotaProviderStub struct {
	request              quota.CheckRequest
	response             quota.CheckResponse
	err                  error
	refreshRequest       quota.RefreshRequest
	refreshResponse      quota.RefreshResponse
	refreshErr           error
	taskID               string
	taskResponse         quota.RefreshTaskResponse
	taskErr              error
	observationsRequest  quota.ObservationsRequest
	observationsResponse quota.ObservationsResponse
	observationsErr      error
}

func (s *quotaProviderStub) Check(ctx context.Context, request quota.CheckRequest) (quota.CheckResponse, error) {
	s.request = request
	if s.err != nil {
		return quota.CheckResponse{}, s.err
	}
	return s.response, nil
}

func (s *quotaProviderStub) Refresh(ctx context.Context, request quota.RefreshRequest) (quota.RefreshResponse, error) {
	s.refreshRequest = request
	if s.refreshErr != nil {
		return quota.RefreshResponse{}, s.refreshErr
	}
	return s.refreshResponse, nil
}

func (s *quotaProviderStub) GetRefreshTask(ctx context.Context, taskID string) (quota.RefreshTaskResponse, error) {
	s.taskID = taskID
	if s.taskErr != nil {
		return quota.RefreshTaskResponse{}, s.taskErr
	}
	return s.taskResponse, nil
}

func (s *quotaProviderStub) GetQuotaObservations(ctx context.Context, request quota.ObservationsRequest) (quota.ObservationsResponse, error) {
	s.observationsRequest = request
	if s.observationsErr != nil {
		return quota.ObservationsResponse{}, s.observationsErr
	}
	return s.observationsResponse, nil
}

func TestQuotaObservationsReturnsCurrentPageQuota(t *testing.T) {
	provider := &quotaProviderStub{observationsResponse: quota.ObservationsResponse{
		Items: []quota.CheckResponse{{
			ID: "auth-1", ObservedAt: time.Date(2026, 8, 31, 1, 0, 0, 0, time.UTC), Quota: []quota.QuotaRow{{Key: "rate_limit.secondary_window", Label: "Weekly", PlanType: "plus"}},
		}},
	}}
	router := NewRouter(nil, nil, nil, nil, AuthConfig{}, nil, "", OptionalProviders{Quota: provider})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/quota/observations", strings.NewReader(`{"auth_indexes":["auth-1","auth-2"],"limit":20}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d body=%s", resp.Code, resp.Body.String())
	}
	if got := strings.Join(provider.observationsRequest.AuthIndexes, ","); got != "auth-1,auth-2" {
		t.Fatalf("expected auth indexes to be forwarded, got %+v", provider.observationsRequest.AuthIndexes)
	}
	if provider.observationsRequest.Limit != 20 {
		t.Fatalf("expected outer observations limit 20, got %d", provider.observationsRequest.Limit)
	}
	body := resp.Body.String()
	if !contains(body, `"items"`) || !contains(body, `"id":"auth-1"`) || !contains(body, `"label":"Weekly"`) || !contains(body, `"planType":"plus"`) {
		t.Fatalf("unexpected response body: %s", body)
	}
	if !contains(body, `"observedAt":"2026-08-31T01:00:00Z"`) || contains(body, `"cachedAt"`) || contains(body, `"expiresAt"`) {
		t.Fatalf("expected durable observation time without task cache metadata: %s", body)
	}
}

func TestQuotaObservationsAllowsMoreThanRefreshLimit(t *testing.T) {
	provider := &quotaProviderStub{}
	router := NewRouter(nil, nil, nil, nil, AuthConfig{}, nil, "", OptionalProviders{Quota: provider})
	authIndexes := make([]string, 21)
	for i := range authIndexes {
		authIndexes[i] = "auth-" + strconv.Itoa(i+1)
	}
	bodyBytes, err := json.Marshal(map[string]any{"auth_indexes": authIndexes, "limit": 50})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/quota/observations", strings.NewReader(string(bodyBytes)))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d body=%s", resp.Code, resp.Body.String())
	}
	if provider.observationsRequest.Limit != 50 || len(provider.observationsRequest.AuthIndexes) != 21 {
		t.Fatalf("expected observations request to bypass refresh limit, got %+v", provider.observationsRequest)
	}
}

func TestQuotaCacheRouteWasRemoved(t *testing.T) {
	router := NewRouter(nil, nil, nil, nil, AuthConfig{}, nil, "", OptionalProviders{Quota: &quotaProviderStub{}})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/quota/cache", strings.NewReader(`{"auth_indexes":["auth-1"]}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	if resp.Code != http.StatusNotFound {
		t.Fatalf("expected removed cache route to return 404, got %d body=%s", resp.Code, resp.Body.String())
	}
}

func TestQuotaRefreshCreatesTasksForCurrentPageAuthIndexes(t *testing.T) {
	provider := &quotaProviderStub{refreshResponse: quota.RefreshResponse{
		Tasks:    []quota.RefreshTaskID{{AuthIndex: "auth-1", TaskID: "task-1"}, {AuthIndex: "auth-2", TaskID: "task-2"}},
		Accepted: 2,
		Limit:    20,
	}}
	router := NewRouter(nil, nil, nil, nil, AuthConfig{}, nil, "", OptionalProviders{Quota: provider})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/quota/refresh", strings.NewReader(`{"auth_indexes":["auth-1","auth-2"],"limit":20}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d body=%s", resp.Code, resp.Body.String())
	}
	if got := strings.Join(provider.refreshRequest.AuthIndexes, ","); got != "auth-1,auth-2" {
		t.Fatalf("expected auth indexes to be forwarded, got %+v", provider.refreshRequest.AuthIndexes)
	}
	if provider.refreshRequest.Limit != 20 {
		t.Fatalf("expected outer refresh limit 20, got %d", provider.refreshRequest.Limit)
	}
	body := resp.Body.String()
	if !contains(body, `"tasks"`) || !contains(body, `"taskId":"task-1"`) || !contains(body, `"accepted":2`) || !contains(body, `"limit":20`) {
		t.Fatalf("unexpected response body: %s", body)
	}
}

func TestQuotaRefreshRejectsTooManyAuthIndexesAtOuterLayer(t *testing.T) {
	provider := &quotaProviderStub{}
	router := NewRouter(nil, nil, nil, nil, AuthConfig{}, nil, "", OptionalProviders{Quota: provider})
	authIndexes := make([]string, 0, 21)
	for i := 0; i < 21; i++ {
		authIndexes = append(authIndexes, `"auth"`)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/quota/refresh", strings.NewReader(`{"auth_indexes":[`+strings.Join(authIndexes, ",")+"]}"))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d body=%s", resp.Code, resp.Body.String())
	}
	if provider.refreshRequest.AuthIndexes != nil {
		t.Fatalf("provider should not be called for oversized refresh request, got %+v", provider.refreshRequest)
	}
}

func TestQuotaRefreshRejectsEmptyAuthIndexes(t *testing.T) {
	provider := &quotaProviderStub{}
	router := NewRouter(nil, nil, nil, nil, AuthConfig{}, nil, "", OptionalProviders{Quota: provider})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/quota/refresh", strings.NewReader(`{"auth_indexes":[],"limit":20}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d body=%s", resp.Code, resp.Body.String())
	}
	if provider.refreshRequest.AuthIndexes != nil {
		t.Fatalf("provider should not be called for empty refresh request, got %+v", provider.refreshRequest)
	}
}

func TestQuotaRefreshTaskReturnsCachedQuota(t *testing.T) {
	provider := &quotaProviderStub{taskResponse: quota.RefreshTaskResponse{
		TaskID:    "task-1",
		AuthIndex: "auth-1",
		Status:    quota.RefreshTaskStatusCompleted,
		Quota:     &quota.CheckResponse{ID: "auth-1", ObservedAt: time.Date(2026, 9, 8, 1, 0, 0, 0, time.UTC), Quota: []quota.QuotaRow{{Key: "rate_limit.primary_window", Label: "5h", PlanType: "pro"}}},
	}}
	router := NewRouter(nil, nil, nil, nil, AuthConfig{}, nil, "", OptionalProviders{Quota: provider})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/quota/refresh/task-1", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d body=%s", resp.Code, resp.Body.String())
	}
	if provider.taskID != "task-1" {
		t.Fatalf("expected task id to be forwarded, got %q", provider.taskID)
	}
	body := resp.Body.String()
	if !contains(body, `"status":"completed"`) || !contains(body, `"quota":{"id":"auth-1"`) || !contains(body, `"observedAt":"2026-09-08T01:00:00Z"`) || !contains(body, `"key":"rate_limit.primary_window"`) || !contains(body, `"planType":"pro"`) || contains(body, `"cachedAt"`) || contains(body, `"expiresAt"`) {
		t.Fatalf("unexpected response body: %s", body)
	}
}

func TestQuotaRefreshTaskMapsNotFoundTo404(t *testing.T) {
	provider := &quotaProviderStub{taskErr: quota.ErrTaskNotFound}
	router := NewRouter(nil, nil, nil, nil, AuthConfig{}, nil, "", OptionalProviders{Quota: provider})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/quota/refresh/missing-task", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d body=%s", resp.Code, resp.Body.String())
	}
}

func TestQuotaDoesNotExposeProviderSpecificEndpoints(t *testing.T) {
	router := NewRouter(nil, nil, nil, nil, AuthConfig{}, nil, "", OptionalProviders{Quota: &quotaProviderStub{}})
	paths := []string{
		"/api/v1/quota/antigravity",
		"/api/v1/quota/codex",
		"/api/v1/quota/gemini-cli",
		"/api/v1/quota/gemini-cli/code-assist",
		"/api/v1/quota/claude",
		"/api/v1/quota/kimi",
	}
	for _, path := range paths {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		if resp.Code != http.StatusNotFound {
			t.Fatalf("expected %s to return 404, got %d", path, resp.Code)
		}
	}
}
