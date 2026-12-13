import { createLazyFileRoute, Link } from "@tanstack/react-router"
import { ArrowLeft, ChevronLeft, ChevronRight } from "lucide-react"
import { useState } from "react"
import {
  formatOutputTPS,
  getRequestEventLabels,
  RequestEvidenceEvent,
} from "@/components/intelligence/request-evidence-event"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { buildEventsExportPath, downloadUsageEventsCSV, useEvents } from "@/hooks/useEvents"
import { ApiError } from "@/lib/api"
import { formatCompact, formatDate } from "@/lib/format"
import { cn } from "@/lib/utils"
import type { UsageEvent } from "@/types/api"
import type { RequestsSearch } from "./requests"

const PAGE_SIZE = 10

function buildCorrelatedAttemptsSearch(provider: string, requestId: string, windowEnd: string): RequestsSearch {
  return {
    provider: provider.trim(),
    model: "",
    modelAlias: "",
    account: "",
    endpoint: "",
    status: "",
    requestId: requestId.trim(),
    minLatencyMS: "",
    failureCode: "",
    windowEnd: windowEnd.trim(),
    result: "",
  }
}

export const Route = createLazyFileRoute("/requests")({
  component: RequestsRoute,
})

function RequestsRoute() {
  const { provider, model, modelAlias, account, endpoint, status, requestId, minLatencyMS = "", failureCode = "", windowEnd, result } = Route.useSearch()
  const navigate = Route.useNavigate()
  return (
    <RequestsPage
      provider={provider}
      model={model}
      modelAlias={modelAlias}
      account={account}
      endpoint={endpoint}
      status={status}
      requestId={requestId}
      minLatencyMS={minLatencyMS}
      failureCode={failureCode}
      windowEnd={windowEnd}
      result={result}
      onFiltersChange={(filters) => void navigate({ search: (current) => ({ ...current, ...filters }) })}
      onCorrelatedAttempts={(search) => void navigate({ search })}
    />
  )
}

export function RequestsPage({
  provider,
  model = "",
  modelAlias = "",
  account = "",
  endpoint = "",
  status = "",
  requestId = "",
  minLatencyMS = "",
  failureCode = "",
  windowEnd = "",
  result = "",
  onFiltersChange,
  onCorrelatedAttempts,
}: {
  provider: string
  model?: string
  modelAlias?: string
  account?: string
  endpoint?: string
  status?: string
  requestId?: string
  minLatencyMS?: string
  failureCode?: string
  windowEnd?: string
  result?: "" | "success" | "failed"
  onFiltersChange?: (filters: { model: string; modelAlias?: string; result: "" | "success" | "failed"; account?: string; endpoint?: string; status?: string; requestId?: string; minLatencyMS?: string; failureCode?: string; windowEnd?: string }) => void
  onCorrelatedAttempts?: (search: RequestsSearch) => void
}) {
  return (
    <ProviderScopedRequestsPage
      key={`${provider}:${model}:${modelAlias}:${account}:${endpoint}:${status}:${requestId}:${minLatencyMS}:${failureCode}:${windowEnd}:${result}`}
      provider={provider}
      model={model}
      modelAlias={modelAlias}
      account={account}
      endpoint={endpoint}
      status={status}
      requestId={requestId}
      minLatencyMS={minLatencyMS}
      failureCode={failureCode}
      windowEnd={windowEnd}
      result={result}
      onFiltersChange={onFiltersChange}
      onCorrelatedAttempts={onCorrelatedAttempts}
    />
  )
}

function ProviderScopedRequestsPage({
  provider,
  model,
  modelAlias,
  account,
  endpoint,
  status,
  requestId,
  minLatencyMS,
  failureCode,
  windowEnd,
  result,
  onFiltersChange,
  onCorrelatedAttempts,
}: {
  provider: string
  model: string
  modelAlias: string
  account: string
  endpoint: string
  status: string
  requestId: string
  minLatencyMS: string
  failureCode: string
  windowEnd: string
  result: "" | "success" | "failed"
  onFiltersChange?: (filters: { model: string; modelAlias?: string; result: "" | "success" | "failed"; account?: string; endpoint?: string; status?: string; requestId?: string; minLatencyMS?: string; failureCode?: string; windowEnd?: string }) => void
  onCorrelatedAttempts?: (search: RequestsSearch) => void
}) {
  const [page, setPage] = useState(1)
  const [selectedEventKey, setSelectedEventKey] = useState<string | null>(null)
  const [modelDraft, setModelDraft] = useState(model)
  const [exportError, setExportError] = useState("")
  const [isExporting, setIsExporting] = useState(false)
  const { data, isLoading, error, refetch } = useEvents("24h", PAGE_SIZE, provider, page, 60_000, {
    model, modelAlias, account, endpoint, status, requestId, minLatencyMS, failureCode, windowEnd, result,
  })
  const hasCompleteData = data !== undefined
  const events = data?.events ?? []
  const selectedEvent = events.find((event) => requestEventKey(event) === selectedEventKey) ?? events[0]
  const effectiveSelectedKey = selectedEvent ? requestEventKey(selectedEvent) : null

  function changePage(nextPage: number) {
    setSelectedEventKey(null)
    setPage(nextPage)
  }

  async function downloadCSV() {
    if (!data?.window_end) {
      return
    }
    setExportError("")
    setIsExporting(true)
    try {
      await downloadUsageEventsCSV(buildEventsExportPath("24h", provider, {
        model,
        modelAlias,
        account,
        endpoint,
        status,
        requestId,
        minLatencyMS,
        failureCode,
        windowEnd: data.window_end,
        result,
      }))
    } catch (error) {
      if (error instanceof ApiError && error.status === 422) {
        setExportError("Too many rows (max 5,000). Narrow filters.")
      } else {
        setExportError("Couldn't download CSV.")
      }
    } finally {
      setIsExporting(false)
    }
  }

  return (
    <div className="animate-slide-up mx-auto max-w-7xl space-y-6">
      <header className="flex flex-col items-start justify-between gap-4 sm:flex-row sm:items-end">
        <div className="min-w-0">
          <Link
            to="/"
            className="mb-3 inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-terracotta-500"
          >
            <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
            Back
          </Link>
          <p className="text-xs font-medium uppercase tracking-wider text-muted-foreground">
            Intelligence
          </p>
          <h1 className="mt-1 font-serif text-3xl font-semibold tracking-tight">Request evidence</h1>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="outline">Last 24h</Badge>
          <Badge variant="terracotta" data-testid="request-provider-scope">
            Provider: {provider || "All providers"}
          </Badge>
          <Button type="button" size="sm" variant="outline" disabled={!data?.window_end || isExporting} onClick={() => void downloadCSV()}>
            {isExporting ? "Preparing CSV…" : "Download CSV"}
          </Button>
        </div>
      </header>

      <p className="text-xs text-muted-foreground">CSV includes this filter, up to 5,000 rows.</p>
      {exportError ? <p role="alert" className="text-sm text-red-500">{exportError}</p> : null}

      <form
        className="grid gap-3 rounded-lg border border-border bg-card p-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] sm:items-end"
        onSubmit={(event) => {
          event.preventDefault()
          onFiltersChange?.({ model: modelDraft.trim(), result })
        }}
      >
        <label className="grid gap-1 text-xs text-muted-foreground">
          Model
          <input
            value={modelDraft}
            onChange={(event) => setModelDraft(event.target.value)}
            placeholder="All models"
            className="h-9 rounded-md border border-input bg-background px-3 text-sm text-foreground outline-hidden focus-visible:ring-2 focus-visible:ring-terracotta-500"
          />
        </label>
        <label className="grid gap-1 text-xs text-muted-foreground">
          Attempt result
          <select
            value={result}
            onChange={(event) => onFiltersChange?.({ model: modelDraft.trim(), result: event.target.value as "" | "success" | "failed" })}
            className="h-9 rounded-md border border-input bg-background px-3 text-sm text-foreground outline-hidden focus-visible:ring-2 focus-visible:ring-terracotta-500"
          >
            <option value="">All</option>
            <option value="success">Success</option>
            <option value="failed">Failed</option>
          </select>
        </label>
        <Button type="submit" variant="outline">Apply</Button>
      </form>

      {modelAlias || account || endpoint || status || failureCode || minLatencyMS ? (
        <div className="flex flex-wrap items-center gap-2" aria-label="Diagnostic filters">
          {modelAlias ? <Badge variant="outline">Alias: {modelAlias}</Badge> : null}
          {account ? <Badge variant="outline">Account: {account}</Badge> : null}
          {endpoint ? <Badge variant="outline">Endpoint: {endpoint}</Badge> : null}
          {status ? <Badge variant="outline">Status: {status.toUpperCase()}</Badge> : null}
          {failureCode ? <Badge variant="outline">CPA failure code: {failureCode}</Badge> : null}
          {minLatencyMS ? <Badge variant="outline">Latency ≥ {minLatencyMS} ms</Badge> : null}
          <Button type="button" size="sm" variant="ghost" onClick={() => onFiltersChange?.({ model, modelAlias: "", result, account: "", endpoint: "", status: "", minLatencyMS: "", failureCode: "", windowEnd: "" })}>
            Clear filters
          </Button>
        </div>
      ) : null}

      {requestId ? (
        <div className="space-y-2 rounded-lg border border-terracotta-200 bg-terracotta-50/70 p-3 text-xs text-terracotta-950 dark:border-terracotta-900/60 dark:bg-terracotta-950/20 dark:text-terracotta-100" aria-label="Correlation scope">
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant="outline" className="max-w-full truncate">Request ID: {requestId}</Badge>
            <Button type="button" size="sm" variant="ghost" onClick={() => onFiltersChange?.({ model, result, requestId: "", windowEnd: "" })}>
              Clear request ID
            </Button>
          </div>
          <p>
            Filtered to this request ID within the 24h window.
          </p>
        </div>
      ) : null}

      {hasCompleteData && error ? (
        <div className="flex items-center justify-between gap-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900 dark:border-amber-900 dark:bg-amber-950/30 dark:text-amber-200">
          <span>Refresh failed. Showing last page.</span>
          <Button type="button" size="sm" variant="outline" onClick={() => void refetch()}>Retry</Button>
        </div>
      ) : null}

      {!hasCompleteData && isLoading ? (
        <div className="grid gap-4 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
          <Skeleton className="h-[420px] w-full" />
          <Skeleton className="h-[280px] w-full" />
        </div>
      ) : !hasCompleteData && error ? (
        <Card>
          <CardContent className="flex min-h-[280px] flex-col items-center justify-center gap-3 text-sm text-red-500">
            <span>{error instanceof ApiError && error.status === 400 ? "Invalid filters" : "Couldn't load request evidence"}</span>
            <Button type="button" size="sm" variant="outline" onClick={() => void refetch()}>Retry</Button>
          </CardContent>
        </Card>
      ) : events.length === 0 ? (
        <Card>
          <CardContent className="flex min-h-[280px] items-center justify-center text-sm text-muted-foreground">
            No recent request evidence
          </CardContent>
        </Card>
      ) : (
        <div className="grid min-w-0 gap-4 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)] lg:items-start">
          <Card className="min-w-0 overflow-hidden">
            <CardHeader className="flex flex-row items-start justify-between gap-4 p-4">
              <div className="min-w-0">
                <CardTitle>Recent attempts</CardTitle>
              </div>
              <Badge variant="outline" className="shrink-0">
                {formatCompact(data?.total_count ?? events.length)} attempts
              </Badge>
            </CardHeader>
            <CardContent className="space-y-3 p-4 pt-0">
              <div className="space-y-2">
                {events.map((event, index) => (
                  <RequestListItem
                    key={requestEventKey(event)}
                    event={event}
                    number={event.id ?? (page - 1) * PAGE_SIZE + index + 1}
                    selected={requestEventKey(event) === effectiveSelectedKey}
                    onSelect={() => setSelectedEventKey(requestEventKey(event))}
                  />
                ))}
              </div>

              <div className="flex items-center justify-between gap-3 border-t border-border pt-3">
                <Button
                  variant="outline"
                  size="sm"
                  aria-label="Previous page"
                  disabled={page <= 1}
                  onClick={() => changePage(page - 1)}
                >
                  <ChevronLeft className="mr-1 h-3.5 w-3.5" aria-hidden="true" />
                  Previous
                </Button>
                <span className="whitespace-nowrap text-xs text-muted-foreground">Page {data?.page} of {data?.total_pages}</span>
                <Button
                  variant="outline"
                  size="sm"
                  aria-label="Next page"
                  disabled={data === undefined || page >= data.total_pages}
                  onClick={() => changePage(page + 1)}
                >
                  Next
                  <ChevronRight className="ml-1 h-3.5 w-3.5" aria-hidden="true" />
                </Button>
              </div>
            </CardContent>
          </Card>

          <Card className="min-w-0">
            <CardHeader className="p-4">
              <CardTitle>Attempt detail</CardTitle>
            </CardHeader>
            <CardContent className="p-4 pt-0">
              <RequestEvidenceEvent event={selectedEvent} label="Selected attempt" detail />
              {selectedEvent.request_id && data?.window_end ? (
                <Button
                  type="button"
                  className="mt-3 w-full"
                  variant="outline"
                  onClick={() => onCorrelatedAttempts?.(buildCorrelatedAttemptsSearch(provider, selectedEvent.request_id || "", data.window_end || ""))}
                >
                  Same request ID
                </Button>
              ) : null}
            </CardContent>
          </Card>
        </div>
      )}
    </div>
  )
}

function RequestListItem({
  event,
  number,
  selected,
  onSelect,
}: {
  event: UsageEvent
  number: number
  selected: boolean
  onSelect: () => void
}) {
  const { keyLabel } = getRequestEventLabels(event)

  return (
    <button
      type="button"
      aria-label={`Select attempt ${number}`}
      aria-pressed={selected}
      onClick={onSelect}
      className={cn(
        "grid w-full min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-3 rounded-lg border p-3 text-left transition-colors focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-terracotta-500",
        selected
          ? "border-terracotta-300 bg-terracotta-50 dark:border-terracotta-800 dark:bg-terracotta-950/30"
          : "border-border hover:bg-muted/60",
      )}
    >
      <div className="min-w-0">
        <p className="truncate text-sm font-medium">{keyLabel}</p>
        <p className="mt-0.5 truncate text-xs text-muted-foreground">
          {event.model || "Unknown model"} · {formatDate(event.timestamp)}
        </p>
      </div>
      <div className="min-w-0 text-right">
        <p className="whitespace-nowrap text-sm font-medium">{formatOutputTPS(event.attempt_facts.output_tps)}</p>
        <p className="mt-0.5 whitespace-nowrap text-xs text-muted-foreground">
          {event.attempt_facts.accounting.total_tokens === null ? "Tokens unavailable" : `${formatCompact(event.attempt_facts.accounting.total_tokens, 2)} tokens`} · {event.failed ? "Failed" : "Success"}
        </p>
      </div>
    </button>
  )
}

function requestEventKey(event: UsageEvent) {
  return String(event.id ?? `${event.timestamp}:${event.source}:${event.model}`)
}
