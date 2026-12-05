import { useState, type KeyboardEvent } from "react"
import { createLazyFileRoute, useNavigate } from "@tanstack/react-router"
import { Activity, BarChart3, Gauge, type LucideIcon } from "lucide-react"
import { KpiCard } from "@/components/intelligence/kpi-card"
import { DashboardActivity, DashboardCharts } from "@/components/intelligence/dashboard-charts"
import { DashboardControls } from "@/components/intelligence/dashboard-controls"
import { DashboardAttention, DashboardInsights } from "@/components/intelligence/dashboard-attention"
import { DashboardCoreEmptyState } from "@/components/intelligence/dashboard-core-empty-state"
import { LiveCapacityCard } from "@/components/intelligence/live-capacity-card"
import { CanonicalTokenComposition } from "@/components/intelligence/canonical-token-composition"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { formatCost, formatCompact, formatPercent } from "@/lib/format"
import { getCanonicalCoverageLabel, TIME_RANGES } from "@/features/usage-intelligence/view-model"
import { useUsageDashboard } from "@/features/usage-intelligence/use-usage-dashboard"
import { resolveDashboardTab, type DashboardTab } from "@/features/usage-intelligence/dashboard-tabs"
import { cn } from "@/lib/utils"

export const Route = createLazyFileRoute("/")({
  component: DashboardPage,
})

const TAB_ITEMS: { value: DashboardTab; label: string; hint: string; icon: LucideIcon }[] = [
  { value: "usage", label: "Usage", hint: "", icon: BarChart3 },
  { value: "health", label: "Health", hint: "Last 24h", icon: Activity },
  { value: "capacity", label: "Capacity", hint: "Live", icon: Gauge },
]

function DashboardTabBar({ active, onSelect }: { active: DashboardTab; onSelect: (tab: DashboardTab) => void }) {
  // WAI-ARIA tabs: arrow keys, Home and End move focus and selection together.
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const index = TAB_ITEMS.findIndex((item) => item.value === active)
    const nextIndex =
      event.key === "ArrowRight" ? (index + 1) % TAB_ITEMS.length
      : event.key === "ArrowLeft" ? (index - 1 + TAB_ITEMS.length) % TAB_ITEMS.length
      : event.key === "Home" ? 0
      : event.key === "End" ? TAB_ITEMS.length - 1
      : -1
    if (nextIndex < 0) return
    event.preventDefault()
    const next = TAB_ITEMS[nextIndex].value
    onSelect(next)
    document.getElementById(`dashboard-tab-${next}`)?.focus()
  }

  return (
    <div role="tablist" aria-label="Dashboard sections" onKeyDown={onKeyDown} className="flex max-w-full items-center overflow-x-auto rounded-lg border border-border bg-card p-1">
      {TAB_ITEMS.map((item) => {
        const Icon = item.icon
        const selected = active === item.value
        return (
          <button
            key={item.value}
            type="button"
            role="tab"
            id={`dashboard-tab-${item.value}`}
            aria-selected={selected}
            aria-controls="dashboard-tab-panel"
            tabIndex={selected ? 0 : -1}
            onClick={() => onSelect(item.value)}
            className={cn(
              "flex shrink-0 items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
              selected ? "bg-foreground text-background" : "text-muted-foreground hover:bg-muted hover:text-foreground",
            )}
          >
            <Icon className="h-3.5 w-3.5" aria-hidden="true" />
            {item.label}
            {item.hint ? <span className="text-[10px] opacity-60">{item.hint}</span> : null}
          </button>
        )
      })}
    </div>
  )
}

function DashboardPage() {
  const search = Route.useSearch()
  const navigate = useNavigate({ from: "/" })
  const activeTab = resolveDashboardTab(search.tab)
  const selectTab = (tab: DashboardTab) => {
    void navigate({ search: tab === "usage" ? {} : { tab } })
  }
  const dashboard = useUsageDashboard(activeTab)
  // Live Capacity stays mounted (hidden) after its first visit so in-flight quota
  // refresh tasks keep polling and keep their results while another tab is open.
  const [capacityVisited, setCapacityVisited] = useState(activeTab === "capacity")
  if (activeTab === "capacity" && !capacityVisited) setCapacityVisited(true)
  const { summary } = dashboard.coreAnalyticsData ?? {}
  const { surfaces, viewModel, loadPlan } = dashboard
  const { providerOptions, leaderboardSortLabel, cacheReadShareCaption, cacheReadShareValue, kpiData } = viewModel
  const canonicalCoverageLabel = getCanonicalCoverageLabel(summary?.accounting)

  return (
    <div className="animate-slide-up mx-auto max-w-7xl space-y-6">
      <DashboardControls
        range={dashboard.range}
        onSelectRange={dashboard.selectRange}
        onSelectGranularity={dashboard.setGranularity}
        effectiveGranularity={dashboard.effectiveGranularity}
        provider={dashboard.provider}
        onSelectProvider={dashboard.setProvider}
        providerOptions={providerOptions}
        headerAction={<DashboardTabBar active={activeTab} onSelect={selectTab} />}
        showTimeControls={activeTab === "usage"}
      />

      <DashboardInsights
        surfaces={surfaces}
        onRetryCore={dashboard.retryCore}
        showError={activeTab !== "usage"}
        rangeLabel={activeTab === "usage" ? undefined : TIME_RANGES.find((item) => item.value === dashboard.range)?.label}
      />

      <div id="dashboard-tab-panel" role="tabpanel" aria-labelledby={`dashboard-tab-${activeTab}`} className="space-y-6">
      {activeTab === "usage" ? (
      <>

      {/* Layer 1 — Trends & distribution over the selected analysis window */}
      {surfaces.core.status === "error" ? (
        <Card>
          <CardContent className="flex min-h-32 flex-col items-center justify-center gap-3 text-center">
            <p className="text-sm text-red-600">Couldn't load usage</p>
            <Button type="button" size="sm" variant="outline" onClick={dashboard.retryCore}>Retry</Button>
          </CardContent>
        </Card>
      ) : surfaces.core.status === "empty" ? (
        <DashboardCoreEmptyState refreshError={surfaces.core.refreshError} onRetry={dashboard.retryCore} />
      ) : (
        <>
          {surfaces.core.status === "ready" && surfaces.core.refreshError ? (
            <div className="flex items-center justify-between gap-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900 dark:border-amber-900 dark:bg-amber-950/30 dark:text-amber-200">
              <span>Refresh failed. Showing last result.</span>
              <Button type="button" size="sm" variant="outline" onClick={dashboard.retryCore}>Retry</Button>
            </div>
          ) : null}
          {/* KPI Cards — 5 compact cards */}
          <div className="grid gap-3 sm:grid-cols-3 lg:grid-cols-5">
        <KpiCard
          label="Cost"
          rawValue={summary?.cost_available ? summary.total_cost : undefined}
          formatter={formatCost}
          valueDecimals={4}
          caption={summary?.cost_status === "available" ? "Complete" : summary?.cost_status === "partial" ? "Incomplete" : "Unavailable"}
          coverageLabel={canonicalCoverageLabel}
          sparkline={kpiData?.cost}
          isLoading={surfaces.kpis.status === "loading"}
          tone="terracotta"
          details={
            summary?.upstream_cost?.attempts ? (
              <p
                className="mt-1 text-xs text-muted-foreground"
                title="Amount the upstream reported charging, summed over attempts that reported it. For BYOK routes this is the router fee only; the provider bills its own charge separately and it is not included. Cost above is the local rate-card estimate."
                data-testid="kpi-upstream-cost"
              >
                Upstream-reported {formatCost(summary.upstream_cost.total_usd)} · {summary.upstream_cost.attempts.toLocaleString("en")} attempts
              </p>
            ) : undefined
          }
        />
        <KpiCard
          label="Tokens"
          rawValue={summary && summary.accounting.valid_attempts > 0 ? summary.total_tokens : undefined}
          caption={viewModel.accountingCaption}
          formatter={(n) => formatCompact(n, 2)}
          sparkline={kpiData?.tokens}
          isLoading={surfaces.kpis.status === "loading"}
          tone="blue"
        />
        <KpiCard
          label="Attempts"
          rawValue={summary?.request_count}
          formatter={(n) => n.toLocaleString("en")}
          sparkline={kpiData?.requests}
          isLoading={surfaces.kpis.status === "loading"}
          tone="violet"
        />
        <KpiCard
          label="Success"
          rawValue={summary?.success_rate}
          formatter={formatPercent}
          valueDecimals={1}
          caption={`${summary?.failure_count ?? 0} failed`}
          sparkline={kpiData?.successRate}
          isLoading={surfaces.kpis.status === "loading"}
          tone="green"
        />
        <KpiCard
          label="Cache"
          rawValue={cacheReadShareValue}
          formatter={formatPercent}
          valueDecimals={1}
          caption={cacheReadShareCaption}
          isLoading={surfaces.kpis.status === "loading"}
          tone="amber"
        />
          </div>
          {summary ? <CanonicalTokenComposition accounting={summary.accounting} /> : null}
        </>
      )}

      <DashboardCharts
        surfaces={surfaces}
        coreAnalyticsData={dashboard.coreAnalyticsData}
        effectiveGranularity={dashboard.effectiveGranularity}
        trendView={dashboard.trendView}
        onSelectTrendView={dashboard.setTrendView}
        leaderboardScope={dashboard.leaderboardScope}
        onSelectLeaderboardScope={dashboard.setLeaderboardScope}
        leaderboardSortLabel={leaderboardSortLabel}
        modelMixMeasure={viewModel.modelMixMeasure}
        modelMixCostStateLabel={viewModel.modelMixCostStateLabel}
        onRetryCore={dashboard.retryCore}
      />
      <DashboardActivity surfaces={surfaces} onRetryHeatmap={dashboard.retryHeatmap} />
      </>
      ) : null}

      {/* Performance and health — fixed 24h diagnostic window */}
      {activeTab === "health" ? (
      <DashboardAttention
        surfaces={surfaces}
        requestEvidenceProvider={loadPlan.fixedWindow.requestEvidence.provider}
        requestEvidenceData={dashboard.requestEvidenceData}
        isRequestEvidenceLoading={dashboard.isRequestEvidenceLoading}
        isRequestEvidenceRefreshing={dashboard.isRequestEvidenceRefreshing}
        requestEvidenceError={dashboard.requestEvidenceError}
        failureDistributionData={dashboard.failureDistributionData}
        isFailureDistributionLoading={dashboard.isFailureDistributionLoading}
        failureDistributionError={dashboard.failureDistributionError}
        modelMappingsData={dashboard.modelMappingsData}
        modelMappingsSummaryData={dashboard.modelMappingsSummaryData}
        isModelMappingsSummaryLoading={dashboard.isModelMappingsSummaryLoading}
        modelMappingsSummaryError={dashboard.modelMappingsSummaryError}
        isModelMappingDetailsLoading={dashboard.isModelMappingDetailsLoading}
        modelMappingDetailsError={dashboard.modelMappingDetailsError}
        onModelMappingsExpandedChange={dashboard.setModelMappingsExpanded}
        attemptPerformanceProvider={dashboard.attemptPerformanceProvider}
        attemptPerformanceProviders={dashboard.attemptPerformanceProviders}
        onSelectPerformanceProvider={dashboard.setAttemptPerformanceProvider}
        performanceProvidersError={dashboard.performanceProvidersError}
        onRetryPerformanceProviders={dashboard.retryPerformanceProviders}
        attemptPerformanceData={dashboard.attemptPerformanceData}
        isAttemptPerformanceLoading={dashboard.isAttemptPerformanceLoading}
        attemptPerformanceError={dashboard.attemptPerformanceError}
        onRetryRequestHealth={dashboard.retryRequestHealth}
        onRetryRequestEvidence={dashboard.retryRequestEvidence}
        onRetryFailureDistribution={dashboard.retryFailureDistribution}
        onRetryModelMappingsSummary={dashboard.retryModelMappingsSummary}
        onRetryModelMappingDetails={dashboard.retryModelMappingDetails}
        onRetryAttemptPerformance={dashboard.retryAttemptPerformance}
      />
      ) : null}

      {/* Live quota and concurrency keep their own refresh cadence. */}
      {capacityVisited ? (
        <div hidden={activeTab !== "capacity"}>
          <LiveCapacityCard provider={loadPlan.fixedWindow.liveCapacity.provider} />
        </div>
      ) : null}
      </div>
    </div>
  )
}
