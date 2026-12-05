package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cpa-usage/internal/cpa"
	"cpa-usage/internal/cpa/dto/response"
	"github.com/gin-gonic/gin"
)

type stubCPAInstanceGuard struct {
	status    cpa.InstanceStatus
	confirmed string
	err       error
}

func (s *stubCPAInstanceGuard) Status() cpa.InstanceStatus { return s.status }

func (s *stubCPAInstanceGuard) ConfirmBinding(_ context.Context, serverID string) (cpa.InstanceStatus, error) {
	s.confirmed = serverID
	if s.err != nil {
		return s.status, s.err
	}
	s.status.BoundServerID = serverID
	s.status.State = cpa.InstanceStatePending
	return s.status, nil
}

type stubCPAInFlightFetcher struct {
	result *response.InFlightRequestsResult
	err    error
}

func (s stubCPAInFlightFetcher) FetchInFlightRequests(context.Context) (*response.InFlightRequestsResult, error) {
	return s.result, s.err
}

func newCPAInstanceTestRouter(guard cpaInstanceGuard, inFlight cpaInFlightFetcher) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	observedAt := time.Date(2026, 12, 5, 6, 30, 0, 0, time.UTC)
	registerCPAInstanceRoutes(router, &CPAInstanceProvider{guard: guard, inFlight: inFlight, now: func() time.Time { return observedAt }})
	return router
}

func TestCPAInstanceRouteReportsMismatch(t *testing.T) {
	guard := &stubCPAInstanceGuard{status: cpa.InstanceStatus{State: cpa.InstanceStateMismatch, BoundServerID: "instance-a", ObservedServerID: "instance-b", MismatchAt: time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC)}}
	recorder := httptest.NewRecorder()
	newCPAInstanceTestRouter(guard, nil).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/cpa/instance", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	if body["state"] != "mismatch" || body["bound_server_id"] != "instance-a" || body["observed_server_id"] != "instance-b" || body["mismatch_at"] == nil || body["last_verified_at"] != nil {
		t.Fatalf("unexpected body %s", recorder.Body)
	}
}

func TestCPAInstanceBindingRouteConfirmsAndRejectsStaleIDs(t *testing.T) {
	guard := &stubCPAInstanceGuard{status: cpa.InstanceStatus{State: cpa.InstanceStateMismatch, BoundServerID: "instance-a", ObservedServerID: "instance-b"}}
	router := newCPAInstanceTestRouter(guard, nil)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/cpa/instance/binding", strings.NewReader(`{}`)))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("missing server_id status = %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/cpa/instance/binding", strings.NewReader(`{"server_id":"instance-b"}`)))
	if recorder.Code != http.StatusOK || guard.confirmed != "instance-b" || !strings.Contains(recorder.Body.String(), `"bound_server_id":"instance-b"`) {
		t.Fatalf("confirm status=%d body=%s confirmed=%q", recorder.Code, recorder.Body, guard.confirmed)
	}

	guard.err = cpa.ErrInstanceBindingConflict
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/cpa/instance/binding", strings.NewReader(`{"server_id":"stale"}`)))
	if recorder.Code != http.StatusConflict {
		t.Fatalf("stale server_id status = %d", recorder.Code)
	}
}

func TestCPAInFlightRouteSortsProvidersAndReportsSupport(t *testing.T) {
	oldest := time.Date(2026, 12, 5, 6, 29, 0, 0, time.UTC)
	fetcher := stubCPAInFlightFetcher{result: &response.InFlightRequestsResult{Supported: true, Payload: response.InFlightRequestsPayload{InFlight: 4, OldestStartedAt: &oldest, ByProvider: map[string]int64{"codex": 1, "claude": 3}}}}
	recorder := httptest.NewRecorder()
	newCPAInstanceTestRouter(&stubCPAInstanceGuard{}, fetcher).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/cpa/in-flight", nil))

	want := `{"supported":true,"in_flight":4,"oldest_started_at":"2026-12-05T06:29:00Z","by_provider":[{"provider":"claude","in_flight":3},{"provider":"codex","in_flight":1}],"observed_at":"2026-12-05T06:30:00Z"}`
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != want {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body)
	}
}

func TestCPAInFlightRouteDistinguishesUnsupportedMismatchAndFailure(t *testing.T) {
	cases := []struct {
		name    string
		fetcher stubCPAInFlightFetcher
		status  int
		body    string
	}{
		{"unsupported", stubCPAInFlightFetcher{result: &response.InFlightRequestsResult{}}, http.StatusOK, `"supported":false`},
		{"mismatch", stubCPAInFlightFetcher{err: errors.Join(cpa.ErrInstanceMismatch)}, http.StatusConflict, "mismatch"},
		{"failure", stubCPAInFlightFetcher{err: errors.New("connection refused")}, http.StatusBadGateway, "unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			newCPAInstanceTestRouter(&stubCPAInstanceGuard{}, tc.fetcher).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/cpa/in-flight", nil))
			if recorder.Code != tc.status || !strings.Contains(recorder.Body.String(), tc.body) {
				t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body)
			}
		})
	}
}
