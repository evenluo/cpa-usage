package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"cpa-usage/internal/cpa"
	"cpa-usage/internal/cpa/dto/response"
	"github.com/gin-gonic/gin"
)

// cpaInFlightTimeout keeps the live concurrency card from waiting on a slow CPA
// for the full client timeout; the page polls again shortly.
const cpaInFlightTimeout = 5 * time.Second

type cpaInstanceGuard interface {
	Status() cpa.InstanceStatus
	ConfirmBinding(context.Context, string) (cpa.InstanceStatus, error)
}

type cpaInFlightFetcher interface {
	FetchInFlightRequests(context.Context) (*response.InFlightRequestsResult, error)
}

// CPAInstanceProvider serves the connected CPA's identity binding and live
// in-flight counts to the operations page.
type CPAInstanceProvider struct {
	guard    cpaInstanceGuard
	inFlight cpaInFlightFetcher
	now      func() time.Time
}

func NewCPAInstanceProvider(guard *cpa.InstanceGuard, inFlight cpaInFlightFetcher) *CPAInstanceProvider {
	return &CPAInstanceProvider{guard: guard, inFlight: inFlight, now: time.Now}
}

type cpaInstanceResponse struct {
	State            cpa.InstanceState `json:"state"`
	BoundServerID    string            `json:"bound_server_id,omitempty"`
	BoundAt          *time.Time        `json:"bound_at,omitempty"`
	ObservedServerID string            `json:"observed_server_id,omitempty"`
	LastVerifiedAt   *time.Time        `json:"last_verified_at,omitempty"`
	MismatchAt       *time.Time        `json:"mismatch_at,omitempty"`
	LastProbeError   string            `json:"last_probe_error,omitempty"`
}

type cpaInstanceBindingRequest struct {
	ServerID string `json:"server_id"`
}

type cpaInFlightProviderCount struct {
	Provider string `json:"provider"`
	InFlight int64  `json:"in_flight"`
}

type cpaInFlightResponse struct {
	Supported       bool                       `json:"supported"`
	InFlight        int64                      `json:"in_flight"`
	OldestStartedAt *time.Time                 `json:"oldest_started_at,omitempty"`
	ByProvider      []cpaInFlightProviderCount `json:"by_provider"`
	ObservedAt      time.Time                  `json:"observed_at"`
}

func optionalUTC(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	utc := value.UTC()
	return &utc
}

func buildCPAInstanceResponse(status cpa.InstanceStatus) cpaInstanceResponse {
	return cpaInstanceResponse{
		State:            status.State,
		BoundServerID:    status.BoundServerID,
		BoundAt:          optionalUTC(status.BoundAt),
		ObservedServerID: status.ObservedServerID,
		LastVerifiedAt:   optionalUTC(status.LastVerifiedAt),
		MismatchAt:       optionalUTC(status.MismatchAt),
		LastProbeError:   status.LastProbeError,
	}
}

func buildCPAInFlightResponse(result *response.InFlightRequestsResult, observedAt time.Time) cpaInFlightResponse {
	out := cpaInFlightResponse{ByProvider: []cpaInFlightProviderCount{}, ObservedAt: observedAt.UTC()}
	if result == nil || !result.Supported {
		return out
	}
	out.Supported = true
	out.InFlight = result.Payload.InFlight
	if result.Payload.OldestStartedAt != nil {
		out.OldestStartedAt = optionalUTC(*result.Payload.OldestStartedAt)
	}
	for provider, count := range result.Payload.ByProvider {
		out.ByProvider = append(out.ByProvider, cpaInFlightProviderCount{Provider: provider, InFlight: count})
	}
	sort.Slice(out.ByProvider, func(i, j int) bool {
		if out.ByProvider[i].InFlight != out.ByProvider[j].InFlight {
			return out.ByProvider[i].InFlight > out.ByProvider[j].InFlight
		}
		return out.ByProvider[i].Provider < out.ByProvider[j].Provider
	})
	return out
}

func registerCPAInstanceRoutes(router gin.IRoutes, provider *CPAInstanceProvider) {
	if provider == nil {
		return
	}
	router.GET("/cpa/instance", func(c *gin.Context) {
		c.JSON(http.StatusOK, buildCPAInstanceResponse(provider.guard.Status()))
	})
	router.POST("/cpa/instance/binding", func(c *gin.Context) {
		var request cpaInstanceBindingRequest
		if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.ServerID) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "server_id is required"})
			return
		}
		status, err := provider.guard.ConfirmBinding(c.Request.Context(), request.ServerID)
		if err != nil {
			if errors.Is(err, cpa.ErrInstanceBindingConflict) {
				c.JSON(http.StatusConflict, gin.H{"error": "server_id no longer matches the bound or observed CPA instance", "instance": buildCPAInstanceResponse(status)})
				return
			}
			writeInternalError(c, "confirm cpa instance binding failed", err)
			return
		}
		slog.Warn("cpa instance binding confirmed by operator", "server_id", status.BoundServerID)
		c.JSON(http.StatusOK, buildCPAInstanceResponse(status))
	})
	router.GET("/cpa/in-flight", func(c *gin.Context) {
		if provider.inFlight == nil {
			writeInternalError(c, "cpa in-flight fetcher is not configured", nil)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), cpaInFlightTimeout)
		defer cancel()
		result, err := provider.inFlight.FetchInFlightRequests(ctx)
		if err != nil {
			if errors.Is(err, cpa.ErrInstanceMismatch) {
				c.JSON(http.StatusConflict, gin.H{"error": "CPA instance mismatch"})
				return
			}
			slog.Warn("fetch cpa in-flight requests failed", "error", err)
			c.JSON(http.StatusBadGateway, gin.H{"error": "CPA in-flight requests unavailable"})
			return
		}
		c.JSON(http.StatusOK, buildCPAInFlightResponse(result, provider.now()))
	})
}
