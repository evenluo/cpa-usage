export type TimeGranularity = "hour" | "day"
export type TimeRange = "today" | "yesterday" | "24h" | "7d" | "30d"
export type CostStatus = "available" | "partial" | "unavailable"
export type CacheReadShareState = "available" | "partial" | "no_cache_data" | "no_prompt_input"

export type AccountingState = "absent" | "valid"
export type AccountingQuality = "complete" | "inconsistent" | "unclassified"

export interface CanonicalComposition<T = number> {
  total_tokens: T
  input: { total_tokens: T; uncached_tokens: T; cache_read_tokens: T; cache_write_tokens: T }
  output: { total_tokens: T; non_reasoning_tokens: T; reasoning_tokens: T }
  unclassified_tokens: T
}

export interface AccountingSummary {
  total_attempts: number
  valid_attempts: number
  coverage_pct: number | null
  states: Record<AccountingState, number>
  valid_quality: Record<AccountingQuality, number>
  composition: CanonicalComposition
}

export interface UsageAttemptFacts {
  generate: boolean | null
  stream: boolean | null
  request_service_tier: string | null
  response_service_tier: string | null
  /** Tier CPA sent upstream after protocol translation and payload overrides. */
  effective_service_tier: string | null
  /** Tier reported inside the upstream usage object. */
  upstream_service_tier: string | null
  /** Model name the upstream response reported; null when not reported. */
  response_model: string | null
  /** Cost the upstream reported for this attempt; null when it reported none. */
  upstream_cost: UpstreamAttemptCost | null
  /** Null for attempts that report reasoning: TTFT cannot bound their generation window. */
  output_tps: number | null
  /** Canonical output over the whole attempt latency, including queueing, prefill and reasoning. */
  end_to_end_output_tps: number | null
  accounting: CanonicalComposition<number | null> & {
    state: AccountingState
    quality: AccountingQuality | null
    input: { cache_write_5m_tokens: number | null; cache_write_1h_tokens: number | null }
  }
}

export interface UpstreamAttemptCost {
  cost_usd: number | null
  is_byok: boolean | null
  /** Charge from the BYOK provider itself; shown beside cost_usd, never added to it. */
  upstream_inference_cost_usd: number | null
}

/** Upstream-reported spend over the attempts whose upstream returned a cost. */
export interface UpstreamCostSummary {
  total_usd: number
  attempts: number
}

export interface AnalyticsSummary {
  accounting: AccountingSummary
  total_cost: number
  total_tokens: number
  request_count: number
  success_count: number
  failure_count: number
  input_tokens: number
  output_tokens: number
  reasoning_tokens: number
  cache_read_tokens: number
  cache_write_tokens: number
  success_rate: number
  cost_available: boolean
  cost_status: CostStatus
  cache_read_share: number
  cache_read_coverage: number
  cache_read_share_state: CacheReadShareState
  estimated_cache_savings?: number
  upstream_cost: UpstreamCostSummary
}

export interface TrendPoint {
  label: string
  total_cost: number
  total_tokens: number
  input_tokens: number
  output_tokens: number
  reasoning_tokens: number
  cache_read_tokens: number
  request_count: number
  success_count: number
  failure_count: number
  cost_available: boolean
  cost_status: CostStatus
  canonical_valid_attempts: number
}

export interface KeyAliasBreakdown {
  label: string
  alias: string
  traceability: string
  identity: string
  auth_type: number
  auth_type_name: string
  type: string
  provider: string
  is_deleted: boolean
  total_cost: number
  total_tokens: number
  request_count: number
  success_count: number
  failure_count: number
  success_rate: number
  last_used_at: string | null
  cost_available: boolean
  cost_status: CostStatus
  canonical_valid_attempts: number
  trend: Array<Pick<TrendPoint, "label" | "total_cost" | "total_tokens" | "cost_available" | "cost_status" | "canonical_valid_attempts">>
}

export interface ModelDistribution {
  model: string
  provider: string
  total_cost: number
  total_tokens: number
  input_tokens: number
  output_tokens: number
  reasoning_tokens: number
  cache_read_tokens: number
  cache_read_share: number
  cache_read_coverage: number
  cache_read_share_state: CacheReadShareState
  estimated_cache_savings?: number
  request_count: number
  success_count: number
  failure_count: number
  success_rate: number
  total_latency_ms: number
  latency_sample_count: number
  average_latency_ms: number
  cost_available: boolean
  cost_status: CostStatus
  canonical_valid_attempts: number
}

export interface Insight {
  type: string
  severity: "green" | "blue" | "violet" | "amber"
  title: string
  detail: string
  subject: string
  metric_label: string
  metric_value: number
  count: number
  cost_status: CostStatus
}

export interface ProviderOption {
  provider: string
  request_count: number
  total_tokens: number
  canonical_valid_attempts: number
  total_cost: number
  cost_available: boolean
  cost_status: CostStatus
}

export interface HeatmapCell {
  hour: number
  in_range: boolean
  bucket_start: string
  bucket_end: string
  total_tokens: number
  total_cost: number
  request_count: number
  failure_count: number
  cost_available: boolean
  cost_status: CostStatus
  canonical_valid_attempts: number
}

export interface HeatmapRow {
  date: string
  label: string
  cells: HeatmapCell[]
}

export interface HeatmapData {
  measure: "tokens"
  max_tokens: number
  max_cost: number
  max_requests: number
  max_failures: number
  rows: HeatmapRow[]
}

export interface AnalyticsCoreResponse {
  granularity?: TimeGranularity
  summary: AnalyticsSummary
  trend: TrendPoint[]
  key_alias_breakdown?: KeyAliasBreakdown[]
  api_key_breakdown?: KeyAliasBreakdown[]
  model_distribution?: ModelDistribution[]
  insights?: Insight[]
  provider_options?: ProviderOption[]
}

export interface AnalyticsHeatmapResponse {
  granularity?: TimeGranularity
  heatmap: HeatmapData
}

export interface AuthRefreshErrorObservation {
  code?: string
  http_status?: number
}

export interface AuthRenewalObservation {
  requires_sign_in?: boolean | null
  renewal_state?: string | null
  recovery_stage?: string | null
  access_token_expires_at?: string | null
  next_refresh_after?: string | null
  next_action?: string | null
  recovery_hint?: string | null
  refresh_error?: AuthRefreshErrorObservation | null
}

export interface CredentialQuotaState {
  exceeded: boolean
  reason?: string | null
  next_recover_at?: string | null
  backoff_level?: number | null
}

/** Latest CPA errors-channel event for a credential; upstream bodies and messages are never included. */
export interface CredentialErrorObservation {
  occurred_at: string
  received_at: string
  provider?: string | null
  model?: string | null
  status_code?: number | null
  code?: string | null
  retryable?: boolean | null
  auth_status?: NonNullable<KeyIdentity["status"]> | null
  disabled: boolean
  unavailable: boolean
  next_retry_after?: string | null
  quota?: CredentialQuotaState | null
  model_state?: {
    name: string
    status?: NonNullable<KeyIdentity["status"]> | null
    unavailable: boolean
    next_retry_after?: string | null
    quota?: CredentialQuotaState | null
  } | null
}

export interface KeyIdentity {
  id: number
  name: string
  displayName: string
  alias: string
  auth_type: number
  auth_type_name: string
  identity: string
  type: string
  provider: string
  disabled: boolean
  status?: "active" | "pending" | "refreshing" | "error" | "disabled" | "unknown" | "other" | null
  unavailable?: boolean | null
  last_refresh?: string | null
  next_retry_after?: string | null
  metadata_observed_at?: string | null
  auth_renewal?: AuthRenewalObservation | null
  passive_quota?: PassiveQuotaObservation | null
  passive_model_quotas?: PassiveModelQuotaObservation[] | null
  credential_error?: CredentialErrorObservation | null
  plan_type?: string | null
  active_start?: string | null
  active_until?: string | null
  total_tokens: number
  canonical_valid_attempts: number
  total_cost: number
  cost_available: boolean
  last_used_at: string | null
}

export interface APIKeyAliasTarget {
  id: string
  identity: string
  displayName: string
  alias: string
  provider: string
  auth_type: number
  auth_type_name: string
  total_requests: number
  success_count: number
  failure_count: number
  input_tokens: number
  output_tokens: number
  reasoning_tokens: number
  cache_read_tokens: number
  total_tokens: number
  canonical_valid_attempts: number
  total_cost: number
  cost_available: boolean
  cost_status: CostStatus
  first_used_at: string | null
  last_used_at: string | null
}

export interface KeyIdentityPage {
  identities: KeyIdentity[]
  total_count: number
  page: number
  page_size: number
  total_pages: number
}

export interface ModelThinkingSupport {
  min?: number
  max?: number
  zero_allowed?: boolean
  dynamic_allowed?: boolean
  levels?: string[]
}

export interface ModelCapability {
  context_length?: number
  input_token_limit?: number
  max_completion_tokens?: number
  output_token_limit?: number
  supported_input_modalities?: string[]
  supported_output_modalities?: string[]
  thinking?: ModelThinkingSupport
}

export interface RegisteredModelSupport {
  id: string
  display_name?: string
  type?: string
  owned_by?: string
  definition_status: "available" | "absent" | "unknown_channel" | "error"
  capability?: ModelCapability
}

export interface AccountModelSupport {
  identity_id: number
  auth_index: string
  display_name: string
  provider: string
  channel?: string
  disabled: boolean
  unavailable: boolean | null
  status: "loaded" | "failed"
  error_code?: "auth_file_missing" | "invalid_upstream_response" | "upstream_error"
  catalog_status: "loaded" | "unknown_channel" | "error"
  registered_models: RegisteredModelSupport[]
}

export interface ModelSupportCoverage {
  model_id: string
  display_name?: string
  observed_supporting_accounts: number
  selected_accounts: number
  single_registered_account_in_scope: boolean | null
}

export interface ModelSupportResponse {
  scope_complete: boolean
  selected_count: number
  loaded_count: number
  accounts: AccountModelSupport[]
  models: ModelSupportCoverage[]
  limits: {
    max_accounts: number
    max_concurrency: number
    timeout_seconds: number
    max_upstream_requests: number
  }
}

export interface QuotaWindow {
  duration?: number
  unit?: string
  seconds?: number
}

export interface QuotaRow {
  key: string
  label?: string
  scope?: string
  metric?: string
  planType?: string
  used?: number
  limit?: number
  remaining?: number
  /** Exact nonnegative decimal balance in provider credits. */
  balance?: string
  unit?: string
  usedPercent?: number
  remainingFraction?: number
  allowed?: boolean
  limitReached?: boolean
  hasCredits?: boolean
  unlimited?: boolean
  overageLimitReached?: boolean
  window?: QuotaWindow
  resetAt?: string
  resetAfterSeconds?: number
}

export interface PassiveQuotaObservation {
  source: "cpa_passive"
  scope: "account"
  observed_at: string
  active_limit?: string
  quota: QuotaRow[]
}

export interface PassiveModelQuotaObservation {
  source: "cpa_passive"
  scope: "model"
  model: string
  observed_at: string
  active_limit?: string
  quota: QuotaRow[]
}

export interface QuotaCheckResponse {
  id: string
  observedAt: string
  quota: QuotaRow[]
}

export interface QuotaObservationsResponse {
  items: QuotaCheckResponse[]
}

export interface QuotaRefreshTaskID {
  authIndex: string
  taskId: string
}

export interface QuotaRefreshRejectedAuthIndex {
  authIndex: string
  error: string
}

export interface QuotaRefreshResponse {
  tasks: QuotaRefreshTaskID[]
  rejected: QuotaRefreshRejectedAuthIndex[]
  accepted: number
  skipped: number
  limit: number
}

export type QuotaRefreshTaskStatus = "queued" | "running" | "completed" | "failed"

export interface QuotaRefreshTaskResponse {
  taskId: string
  authIndex: string
  status: QuotaRefreshTaskStatus
  quota?: QuotaCheckResponse
  error?: string
}

export interface APIKeyAliasTargetPage {
  api_keys: APIKeyAliasTarget[]
  total_count: number
  page: number
  page_size: number
  total_pages: number
}

export interface UsageEvent {
  attempt_facts: UsageAttemptFacts
  id?: number
  timestamp: string
  model: string
  model_alias?: string
  endpoint?: string
  request_id?: string
  status_code?: number
  failure_code?: string
  executor_type?: string
  reasoning_effort?: string
  source: string
  auth_index?: string
  api_key_alias?: string
  api_key_display?: string
  failed: boolean
  latency_ms: number
  ttft_ms: number | null
}

export interface UsageEventsPage {
  events: UsageEvent[]
  window_end?: string
  total_count: number
  page: number
  page_size: number
  total_pages: number
}

export interface UsageDiagnosticSelection {
  provider?: string
  model?: string
  modelAlias?: string
  account?: string
  endpoint?: string
  status?: string
  requestId?: string
  minLatencyMS?: string
  failureCode?: string
  windowEnd?: string
}

export interface UsageModelMapping {
  model_alias: string
  model: string
  provider: string
  attempt_count: number
  canonical_valid_attempts: number
  failure_count: number
  failure_share: number
  latency_sample_count: number
  mean_latency_ms: number
  total_cost: number
  cost_available: boolean
  cost_status: CostStatus
}

export interface UsageModelMappingDistribution {
  window_start: string
  window_end: string
  total_attempts: number
  observed_alias_attempts: number
  canonical_valid_attempts: number
  missing_alias_attempts: number
  alias_coverage: number
  observed_total_cost: number
  observed_cost_available: boolean
  observed_cost_status: CostStatus
  mappings: UsageModelMapping[]
  other_attempts: number
}

export interface UsageFailureBreakdownItem {
  value: string
  label: string
  category?: string
  count: number
}

export interface UsageFailureBreakdown {
  items: UsageFailureBreakdownItem[]
  other_count: number
}

export interface UsageFailureDistribution {
  window_start: string
  window_end: string
  total_failures: number
  categories: UsageFailureBreakdown
  statuses: UsageFailureBreakdown
  providers: UsageFailureBreakdown
  accounts: UsageFailureBreakdown
  models: UsageFailureBreakdown
  endpoints: UsageFailureBreakdown
  failure_codes: UsageFailureBreakdown
}

export interface UsagePercentileDistribution {
  population_count: number
  sample_count: number
  coverage: number | null
  p50: number | null
  p95: number | null
  histogram: {
    upper_bound: number
    counts: number[]
  } | null
}

export interface UsageOutputTPSDistribution {
  population_count: number
  sample_count: number
  coverage: number | null
  p50: number | null
  /** Low tail: 90% of valid samples are at least this fast. */
  p10: number | null
  /** Fixed bands; `edges[i]` is band i's inclusive lower bound and the last band is open-ended. */
  bands: {
    edges: number[]
    counts: number[]
  } | null
}

export interface UsageExecutionPopulation {
  generating_streaming: number
  non_generating: number
  non_streaming: number
  unknown: number
}

export interface UsageAttemptPerformanceSummary {
  attempt_count?: number
  successful_attempts: number
  failed_attempts: number
  successful_execution: UsageExecutionPopulation
  latency_ms: {
    successful: UsagePercentileDistribution
    failed: UsagePercentileDistribution
  }
  ttft_ms: {
    generating_streaming: UsagePercentileDistribution
    unknown_execution: UsagePercentileDistribution
  }
  output_tps: {
    generating_streaming: UsageOutputTPSDistribution
  }
  end_to_end_output_tps: {
    generating_streaming: UsageOutputTPSDistribution
  }
}

export interface UsagePerformanceBreakdownItem extends UsageAttemptPerformanceSummary {
  value: string
  label: string
  attempt_count: number
}

export interface UsagePerformanceBreakdown {
  items: UsagePerformanceBreakdownItem[]
  other_count: number
}

export interface UsageAttemptPerformance extends UsageAttemptPerformanceSummary {
  window_start: string
  window_end: string
  total_attempts: number
  providers: UsagePerformanceBreakdown
  models: UsagePerformanceBreakdown
  accounts: UsagePerformanceBreakdown
}

export interface PricingEntry {
  model: string
  prompt_price_per_1m: number
  completion_price_per_1m: number
  cache_price_per_1m: number
  /** Null keeps cache-write input at the prompt rate. */
  cache_write_price_per_1m: number | null
  /** Null keeps 1h-TTL cache-write input at the cache-write rate. */
  cache_write_1h_price_per_1m: number | null
  /** Rates for attempts billed at the priority (OpenAI "Fast") tier. On save, null clears them. */
  priority: ServiceTierPrices | null
  /** Rates for attempts billed at the flex tier. On save, null clears them. */
  flex: ServiceTierPrices | null
}

/** Optional per-1M rates of one service tier; each null keeps the standard rate. */
export interface ServiceTierPrices {
  prompt_price_per_1m: number | null
  completion_price_per_1m: number | null
  cache_price_per_1m: number | null
  /** Null keeps the standard cache-write rate, then the tier prompt rate. */
  cache_write_price_per_1m: number | null
}

export type PriceSyncSource = "litellm" | "models.dev"
export type PriceSyncStatus = "new" | "changed" | "unchanged" | "not_found"

/** One model's catalog diff. Proposed keeps stored rates the catalog does not state. */
export interface PriceSyncModel {
  model: string
  status: PriceSyncStatus
  catalog_key: string
  current: PricingEntry | null
  proposed: PricingEntry | null
  changed_fields: string[]
  notes: string[]
}

export interface PriceSyncPreview {
  source: PriceSyncSource
  fetched_at: string
  catalog_models: number
  models: PriceSyncModel[]
}

export interface PricingPayload {
  pricing: PricingEntry[]
}

export interface UsedModelsPayload {
  models: string[]
}

export interface StatusPayload {
  running?: boolean
  sync_running?: boolean
  last_status?: string
  last_run_at?: string
  last_error?: string
  last_warning?: string
  timezone?: string
  version?: string
  rollup_backfill?: {
    status: string
    target_bucket_start?: string
    covered_bucket_start?: string
    started_at?: string
    completed_at?: string
    failed_at?: string
    last_error?: string
  }
  ingestion?: IngestionStatusPayload
}

/** Ingestion health carried by /status. */
export interface IngestionStatusPayload {
  usage_subscription_state?: string
  errors_subscription_state?: string
  redis_inbox_pending?: number
  redis_events_processed_total?: number
  redis_events_processed_batches_total?: number
  redis_events_last_processed_at?: string
  redis_events_processing_rate_per_minute?: number
  db_unavailable?: boolean
}

export interface AuthSessionPayload {
  authenticated: boolean
}

export interface ServiceHealthBlock {
  start_time: string
  end_time: string
  success: number
  failure: number
  rate: number
}

export interface ServiceHealth {
  total_success: number
  total_failure: number
  success_rate: number
  rows: number
  columns: number
  bucket_seconds: number
  window_start: string
  window_end: string
  block_details: ServiceHealthBlock[]
}

export interface RequestHealthResponse {
  service_health: ServiceHealth
}

export type CPAInstanceState = "pending" | "verified" | "unsupported" | "mismatch"

/** GET /api/v1/cpa/instance: the CPA server ID this database is bound to. */
export interface CPAInstancePayload {
  state: CPAInstanceState
  bound_server_id?: string
  bound_at?: string
  observed_server_id?: string
  last_verified_at?: string
  mismatch_at?: string
  last_probe_error?: string
}

export interface CPAInFlightProviderCount {
  provider: string
  in_flight: number
}

/** GET /api/v1/cpa/in-flight: live CPA request counts; supported=false means CPA < v8.0.70. */
export interface CPAInFlightPayload {
  supported: boolean
  in_flight: number
  oldest_started_at?: string
  by_provider: CPAInFlightProviderCount[]
  observed_at: string
}
