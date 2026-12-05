package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"cpa-usage/internal/poller"
	"cpa-usage/internal/quota"
	repodto "cpa-usage/internal/repository/dto"
	"cpa-usage/internal/service"
	"cpa-usage/internal/version"
	"github.com/gin-gonic/gin"
)

const appBasePathPlaceholder = "__APP_BASE_PATH__"
const manualSyncRateLimitWindow = time.Second

type syncLimiter struct {
	mu       sync.Mutex
	window   time.Duration
	lastSync time.Time
}

func (l *syncLimiter) allow(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.lastSync.IsZero() && now.Sub(l.lastSync) < l.window {
		return false
	}
	l.lastSync = now
	return true
}

type StatusProvider interface {
	Status() poller.Status
}

type SyncRunner interface {
	SyncNow(ctx context.Context) error
}

type QuotaProvider interface {
	Check(context.Context, quota.CheckRequest) (quota.CheckResponse, error)
	GetQuotaObservations(context.Context, quota.ObservationsRequest) (quota.ObservationsResponse, error)
	Refresh(context.Context, quota.RefreshRequest) (quota.RefreshResponse, error)
	GetRefreshTask(context.Context, string) (quota.RefreshTaskResponse, error)
}

// UsageProvider 是 Usage Overview、Request Evidence 与 Analysis 读模型的 HTTP 层入口 seam；
// 实现由 repository 的 UsageReader 提供，衍生指标（如 Output TPS）在读模型内计算。
type UsageProvider interface {
	GetUsageOverview(context.Context, repodto.UsageOverviewFilter) (*repodto.UsageOverviewRecord, error)
	GetRequestHealth(context.Context, repodto.UsageOverviewFilter) (*repodto.UsageOverviewHealthRecord, error)
	ListUsageEvents(context.Context, repodto.UsageEventListFilter) (*repodto.UsageEventsPageRecord, error)
	GetUsageFailureDistribution(context.Context, repodto.UsageDiagnosticFilter) (*repodto.UsageFailureDistributionRecord, error)
	GetUsageModelMappings(context.Context, repodto.UsageDiagnosticFilter) (*repodto.UsageModelMappingDistributionRecord, error)
	GetUsageModelMappingsSummary(context.Context, repodto.UsageDiagnosticFilter) (*repodto.UsageModelMappingSummaryRecord, error)
	GetUsageAttemptPerformance(context.Context, repodto.UsageDiagnosticFilter) (*repodto.UsageAttemptPerformanceRecord, error)
	ListUsagePerformanceProviders(context.Context, repodto.UsageTimeScope) (*repodto.UsagePerformanceProviderOptionsRecord, error)
	ListUsageEventFilterOptions(context.Context, repodto.UsageTimeScope) (*repodto.UsageEventFilterOptionsRecord, error)
	GetUsageAnalysis(context.Context, repodto.UsageTimeScope) ([]repodto.UsageAnalysisAPIStatRecord, []repodto.UsageAnalysisModelStatRecord, error)
}

// RollupBackfillStatusProvider 是 status 读模型的 HTTP 层入口 seam；
// 实现由 repository 的 RollupBackfillReader 提供。
type RollupBackfillStatusProvider interface {
	GetRollupBackfillStatus(context.Context) (repodto.RollupBackfillStatus, error)
}

// OptionalProviders 承载可选 provider：nil 字段表示该 provider 未接入，
// 空 struct 等价于全部未接入，各路由注册函数按字段自行处理 nil。
type OptionalProviders struct {
	Analytics      AnalyticsProvider
	UsageIdentity  UsageIdentityProvider
	KeyAlias       service.KeyAliasProvider
	Quota          QuotaProvider
	AccountStatus  AccountStatusProvider
	ModelSupport   ModelSupportProvider
	RollupBackfill RollupBackfillStatusProvider
	Ingestion      IngestionStatusProvider
	CPAInstance    *CPAInstanceProvider
	PriceSync      service.PriceSyncProvider
}

type syncUserMessageError interface {
	UserMessage() string
}

func NewRouter(
	staticFS fs.FS,
	statusProvider StatusProvider,
	usageProvider UsageProvider,
	pricingProvider service.PricingProvider,
	authConfig AuthConfig,
	authHandler *authHandler,
	basePath string,
	optionalProviders OptionalProviders,
) *gin.Engine {
	router := gin.New()
	if err := router.SetTrustedProxies(authConfig.TrustedProxies); err != nil {
		panic(err)
	}
	router.Use(gin.Recovery())

	appGroup := router.Group(basePath)
	registerHealthRoutes(appGroup)

	apiV1 := appGroup.Group("/api/v1")
	apiV1.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "ok"})
	})

	authGroup := apiV1.Group("/auth")
	if authHandler == nil {
		authHandler = NewAuthHandler(authConfig, nil)
	}
	authHandler.registerRoutes(authGroup)

	protected := apiV1.Group("")
	protected.Use(authHandler.middleware())
	registerStatusRoutes(protected, statusProvider, optionalProviders.RollupBackfill, optionalProviders.Ingestion)
	registerSyncRoutes(protected, statusProvider, &syncLimiter{window: manualSyncRateLimitWindow})
	registerUsageOverviewRoute(protected, usageProvider)
	registerUsageAnalysisRoute(protected, usageProvider)
	registerAnalyticsRoutes(protected, optionalProviders.Analytics)
	registerUsageEventsRoute(protected, usageProvider, optionalProviders.UsageIdentity, optionalProviders.KeyAlias)
	registerUsageFailuresRoute(protected, usageProvider, optionalProviders.UsageIdentity)
	registerUsageModelMappingsRoute(protected, usageProvider)
	registerUsagePerformanceProvidersRoute(protected, usageProvider)
	registerUsagePerformanceRoute(protected, usageProvider, optionalProviders.UsageIdentity)
	registerUsageIdentityRoutes(protected, optionalProviders.UsageIdentity, optionalProviders.KeyAlias, optionalProviders.AccountStatus)
	registerModelSupportRoute(protected, optionalProviders.ModelSupport)
	registerPricingRoutes(protected, pricingProvider)
	registerPriceSyncRoutes(protected, optionalProviders.PriceSync)
	registerQuotaRoutes(protected, optionalProviders.Quota)
	registerCPAInstanceRoutes(protected, optionalProviders.CPAInstance)

	if staticFS != nil {
		if indexFile, err := staticFS.Open("index.html"); err == nil {
			_ = indexFile.Close()
			httpFS := http.FS(staticFS)
			serveIndex := func(c *gin.Context) {
				indexHTML, err := renderIndexHTML(staticFS, basePath)
				if err != nil {
					c.Status(http.StatusNotFound)
					return
				}
				setHTMLCacheHeaders(c)
				c.Data(http.StatusOK, "text/html; charset=utf-8", indexHTML)
			}
			serveAsset := func(c *gin.Context) {
				assetPath := "assets/" + strings.TrimPrefix(c.Param("filepath"), "/")
				if assetFile, err := staticFS.Open(assetPath); err == nil {
					_ = assetFile.Close()
					setStaticAssetCacheHeaders(c)
					c.FileFromFS(assetPath, httpFS)
					return
				}
				c.Status(http.StatusNotFound)
			}

			redirectBasePath := func(c *gin.Context) {
				target := basePath + "/"
				if c.Request.URL.RawQuery != "" {
					target += "?" + c.Request.URL.RawQuery
				}
				c.Redirect(http.StatusPermanentRedirect, target)
			}
			if basePath != "" {
				appGroup.GET("", redirectBasePath)
				appGroup.HEAD("", redirectBasePath)
			}
			appGroup.GET("/", serveIndex)
			appGroup.GET("/index.html", serveIndex)
			appGroup.HEAD("/index.html", serveIndex)
			appGroup.GET("/assets/*filepath", serveAsset)
			appGroup.HEAD("/assets/*filepath", serveAsset)
			router.NoRoute(func(c *gin.Context) {
				requestPath, ok := stripBasePath(basePath, c.Request.URL.Path)
				if !ok {
					c.Status(http.StatusNotFound)
					return
				}
				if strings.HasPrefix(requestPath, "/api/") {
					c.Status(http.StatusNotFound)
					return
				}

				if assetPath, ok := staticAssetPath(requestPath); ok {
					if assetFile, err := staticFS.Open(assetPath); err == nil {
						_ = assetFile.Close()
						setStaticAssetCacheHeaders(c)
						c.FileFromFS(assetPath, httpFS)
						return
					}
				}

				serveIndex(c)
			})
		}
	}

	return router
}

func setHTMLCacheHeaders(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")
}

func setStaticAssetCacheHeaders(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
}

func renderIndexHTML(staticFS fs.FS, basePath string) ([]byte, error) {
	indexFile, err := staticFS.Open("index.html")
	if err != nil {
		return nil, err
	}
	defer indexFile.Close()
	indexHTML, err := io.ReadAll(indexFile)
	if err != nil {
		return nil, err
	}

	return bytes.ReplaceAll(
		indexHTML,
		[]byte(strconv.Quote(appBasePathPlaceholder)),
		[]byte(strconv.Quote(basePath)),
	), nil
}

func cleanURLPath(requestPath string) string {
	cleaned := path.Clean(requestPath)
	if cleaned == "." {
		return "/"
	}
	if !strings.HasPrefix(cleaned, "/") {
		return "/" + cleaned
	}
	return cleaned
}

func staticAssetPath(requestPath string) (string, bool) {
	cleaned := cleanURLPath(requestPath)
	if strings.Contains(cleaned, "\\") {
		return "", false
	}
	relPath := strings.TrimPrefix(cleaned, "/")
	if relPath == "" {
		return "", false
	}
	return relPath, true
}

func stripBasePath(basePath, requestPath string) (string, bool) {
	cleaned := cleanURLPath(requestPath)
	if basePath == "" {
		return cleaned, true
	}
	if cleaned == basePath {
		return "/", true
	}
	if !strings.HasPrefix(cleaned, basePath+"/") {
		return "", false
	}
	trimmed := strings.TrimPrefix(cleaned, basePath)
	if trimmed == "" {
		return "/", true
	}
	return trimmed, true
}

type statusResponse struct {
	Running        bool                         `json:"running"`
	SyncRunning    bool                         `json:"sync_running"`
	Timezone       string                       `json:"timezone"`
	Version        string                       `json:"version"`
	RollupBackfill rollupBackfillStatusResponse `json:"rollup_backfill"`
	LastRunAt      *time.Time                   `json:"last_run_at,omitempty"`
	LastError      string                       `json:"last_error,omitempty"`
	LastWarning    string                       `json:"last_warning,omitempty"`
	LastStatus     string                       `json:"last_status,omitempty"`
	Ingestion      *IngestionStatus             `json:"ingestion,omitempty"`
}

// IngestionStatusProvider reports usage ingestion health for /status.
type IngestionStatusProvider interface {
	IngestionStatus(context.Context) IngestionStatus
}

// IngestionStatus holds only aggregate counters and state strings.
type IngestionStatus struct {
	UsageSubscriptionState        string     `json:"usage_subscription_state,omitempty"`
	ErrorsSubscriptionState       string     `json:"errors_subscription_state,omitempty"`
	InboxPending                  *int64     `json:"redis_inbox_pending,omitempty"`
	EventsProcessedTotal          *int64     `json:"redis_events_processed_total,omitempty"`
	EventsProcessedBatchesTotal   *int64     `json:"redis_events_processed_batches_total,omitempty"`
	EventsLastProcessedAt         *time.Time `json:"redis_events_last_processed_at,omitempty"`
	EventsProcessingRatePerMinute *float64   `json:"redis_events_processing_rate_per_minute,omitempty"`
	DBUnavailable                 bool       `json:"db_unavailable,omitempty"`
}

type syncStatusResponse struct {
	Running     bool       `json:"running"`
	SyncRunning bool       `json:"sync_running"`
	Timezone    string     `json:"timezone"`
	Version     string     `json:"version"`
	LastRunAt   *time.Time `json:"last_run_at,omitempty"`
	LastError   string     `json:"last_error,omitempty"`
	LastWarning string     `json:"last_warning,omitempty"`
	LastStatus  string     `json:"last_status,omitempty"`
}

type rollupBackfillStatusResponse struct {
	Status             string     `json:"status"`
	TargetBucketStart  *time.Time `json:"target_bucket_start,omitempty"`
	CoveredBucketStart *time.Time `json:"covered_bucket_start,omitempty"`
	StartedAt          *time.Time `json:"started_at,omitempty"`
	CompletedAt        *time.Time `json:"completed_at,omitempty"`
	FailedAt           *time.Time `json:"failed_at,omitempty"`
	LastError          string     `json:"last_error,omitempty"`
}

func registerStatusRoutes(router gin.IRoutes, statusProvider StatusProvider, rollupBackfillProvider RollupBackfillStatusProvider, ingestionProvider IngestionStatusProvider) {
	router.GET("/status", func(c *gin.Context) {
		rollupBackfillStatus, err := loadRollupBackfillStatus(c.Request.Context(), rollupBackfillProvider)
		if err != nil {
			writeInternalError(c, "rollup backfill status is unavailable", err)
			return
		}
		pollerStatus := poller.Status{}
		if statusProvider != nil {
			pollerStatus = statusProvider.Status()
		}
		response := buildStatusResponse(pollerStatus, rollupBackfillStatus)
		if ingestionProvider != nil {
			ingestion := ingestionProvider.IngestionStatus(c.Request.Context())
			response.Ingestion = &ingestion
		}
		c.JSON(http.StatusOK, response)
	})
}

func manualSyncErrorMessage(err error) string {
	var userMessage syncUserMessageError
	if errors.As(err, &userMessage) && userMessage.UserMessage() != "" {
		return userMessage.UserMessage()
	}
	return "Sync failed"
}

func registerSyncRoutes(router gin.IRoutes, statusProvider StatusProvider, limiter *syncLimiter) {
	router.POST("/sync", func(c *gin.Context) {
		if limiter != nil && !limiter.allow(time.Now()) {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "Sync rate limit exceeded"})
			return
		}

		syncRunner, ok := statusProvider.(SyncRunner)
		if !ok || syncRunner == nil {
			writeInternalError(c, "sync runner is not configured", nil)
			return
		}

		if err := syncRunner.SyncNow(c.Request.Context()); err != nil {
			if errors.Is(err, poller.ErrSyncAlreadyRunning) {
				c.JSON(http.StatusConflict, gin.H{"error": "Sync already running"})
				return
			}
			if errors.Is(err, poller.ErrSyncUnavailable) {
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Sync unavailable"})
				return
			}
			slog.Error("manual sync failed", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": manualSyncErrorMessage(err)})
			return
		}

		if statusProvider, ok := syncRunner.(StatusProvider); ok {
			c.JSON(http.StatusOK, buildSyncStatusResponse(statusProvider.Status()))
			return
		}
		c.JSON(http.StatusOK, gin.H{"sync_running": false})
	})
}

func loadRollupBackfillStatus(ctx context.Context, provider RollupBackfillStatusProvider) (repodto.RollupBackfillStatus, error) {
	if provider == nil {
		return repodto.RollupBackfillStatus{Status: repodto.RollupBackfillStatusPending}, nil
	}
	status, err := provider.GetRollupBackfillStatus(ctx)
	if err != nil {
		return repodto.RollupBackfillStatus{}, err
	}
	return repodto.NormalizeRollupBackfillStatus(status), nil
}

func buildStatusResponse(status poller.Status, rollupBackfill repodto.RollupBackfillStatus) statusResponse {
	response := statusResponse{
		Running:        status.Running,
		SyncRunning:    status.SyncRunning,
		Timezone:       time.Local.String(),
		Version:        version.Version,
		RollupBackfill: buildRollupBackfillStatusResponse(rollupBackfill),
		LastError:      status.LastError,
		LastWarning:    status.LastWarning,
		LastStatus:     status.LastStatus,
	}
	if !status.LastRunAt.IsZero() {
		lastRunAt := status.LastRunAt.UTC()
		response.LastRunAt = &lastRunAt
	}
	return response
}

func buildSyncStatusResponse(status poller.Status) syncStatusResponse {
	response := syncStatusResponse{
		Running:     status.Running,
		SyncRunning: status.SyncRunning,
		Timezone:    time.Local.String(),
		Version:     version.Version,
		LastError:   status.LastError,
		LastWarning: status.LastWarning,
		LastStatus:  status.LastStatus,
	}
	if !status.LastRunAt.IsZero() {
		lastRunAt := status.LastRunAt.UTC()
		response.LastRunAt = &lastRunAt
	}
	return response
}

func buildRollupBackfillStatusResponse(status repodto.RollupBackfillStatus) rollupBackfillStatusResponse {
	status = repodto.NormalizeRollupBackfillStatus(status)
	return rollupBackfillStatusResponse{
		Status:             status.Status,
		TargetBucketStart:  status.TargetBucketStart,
		CoveredBucketStart: status.CoveredBucketStart,
		StartedAt:          status.StartedAt,
		CompletedAt:        status.CompletedAt,
		FailedAt:           status.FailedAt,
		LastError:          status.LastError,
	}
}
