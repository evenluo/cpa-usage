import { createLazyFileRoute, useNavigate } from "@tanstack/react-router"
import { useEffect, useState } from "react"
import { Activity, AlertCircle, AlertTriangle, CheckCircle2, Clock, Fingerprint, Gauge, Inbox, KeyRound, RefreshCw, Server, Zap } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { useToast } from "@/components/providers/toast-provider"
import { useAuth, useLogout } from "@/hooks/useAuth"
import { useManualSync, useMetrics, useStatus } from "@/hooks/useStatus"
import { ApiError } from "@/lib/api"
import { formatDate } from "@/lib/format"
import { deriveIngestionObservations } from "@/features/operations/ingestion-observations"
import {
  deriveCPAInstanceObservation,
  deriveInFlightObservation,
  formatInFlightAge,
  shortServerID,
} from "@/features/operations/cpa-instance"
import { useCPAInFlight, useCPAInstance, useConfirmCPAInstanceBinding } from "@/hooks/useCPAInstance"
import type { CPAInFlightPayload, CPAInstancePayload, MetricsPayload, StatusPayload } from "@/types/api"

export const Route = createLazyFileRoute("/operations")({
  component: OperationsPage,
})

function syncStatusLabel(status?: string): string {
  switch (status) {
    case "empty":
      return "No new events"
    case "completed":
      return "Completed"
    case "completed_with_warnings":
      return "Completed with warnings"
    case "failed":
      return "Failed"
    case "":
    case undefined:
      return "No sync status"
    default:
      return status.replace(/_/g, " ")
  }
}

export function RollupCoverage({ status }: { status?: StatusPayload }) {
  const rollup = status?.rollup_backfill
  const rollupLabel = rollup?.status ? `Rollup ${rollup.status.replace(/_/g, " ")}` : "No rollup"

  return (
    <div className="rounded-lg border border-border p-3">
      <Badge variant={rollup?.status === "failed" ? "amber" : "outline"}>{rollupLabel}</Badge>
      <p className="mt-2 text-xs text-muted-foreground">
        {rollup?.covered_bucket_start ? `Coverage through ${formatDate(rollup.covered_bucket_start)}` : "No coverage yet"}
      </p>
      {rollup?.target_bucket_start ? (
        <p className="mt-1 text-xs text-muted-foreground">Target {formatDate(rollup.target_bucket_start)}</p>
      ) : null}
      {rollup?.last_error ? <p className="mt-2 text-xs text-red-600">{rollup.last_error}</p> : null}
    </div>
  )
}

function runtimeDotClass(label: string): string {
  switch (label) {
    case "Active":
      return "bg-emerald-500"
    case "Idle":
      return "bg-sky-500"
    case "Stopped":
      return "bg-amber-500"
    default:
      return "bg-muted-foreground/50"
  }
}

export function IngestionObservations({ metrics, isLoading, isError }: {
  metrics?: MetricsPayload
  isLoading: boolean
  isError: boolean
}) {
  if (isLoading) {
    return <Skeleton className="h-40 w-full" />
  }
  if (isError || !metrics) {
    return (
      <div className="rounded-lg border border-border p-3">
        <p className="text-sm font-semibold">Ingestion metrics unavailable</p>
        <p className="mt-1 text-xs text-muted-foreground">Couldn't load metrics.</p>
      </div>
    )
  }

  const observations = deriveIngestionObservations(metrics)
  const rows = [
    ["Inbox pending", Inbox, observations.backlog],
    ["Last batch", Clock, {
      ...observations.lastProcessed,
      label: observations.lastProcessed.observedAt ? formatDate(observations.lastProcessed.observedAt) : observations.lastProcessed.label,
    }],
    ["Processing rate", Gauge, observations.processingRate],
    ["Runtime", Activity, observations.runtime],
  ] as const

  return (
    <section aria-labelledby="ingestion-observations-heading">
      <div>
        <h2 id="ingestion-observations-heading" className="text-sm font-semibold">Ingestion</h2>
        <p className="mt-1 text-xs text-muted-foreground">Local process metrics</p>
      </div>
      <div className="mt-3 grid gap-3 sm:grid-cols-2">
        {rows.map(([title, Icon, observation]) => (
          <div key={title} className="rounded-lg border border-border p-3">
            <p className="flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
              <Icon className="h-3.5 w-3.5 shrink-0 opacity-75" aria-hidden="true" />
              {title}
            </p>
            <p className="mt-1 flex items-center gap-1.5 text-sm font-semibold tabular-nums">
              {title === "Runtime" && (
                <span
                  aria-hidden="true"
                  className={`h-2 w-2 shrink-0 rounded-full ${runtimeDotClass(observation.label)}`}
                />
              )}
              {observation.label}
            </p>
            <p className="mt-1 text-xs text-muted-foreground">{observation.detail}</p>
          </div>
        ))}
      </div>
    </section>
  )
}

function ServerIDText({ serverID }: { serverID?: string }) {
  return (
    <span className="font-mono" title={serverID}>
      {shortServerID(serverID)}
    </span>
  )
}

/**
 * Shown only on a positive server-ID mismatch. Switching rebinds this database to
 * the instance now answering; keeping waits for the bound instance to return.
 */
export function CPAInstanceMismatchBanner({ instance, isPending, onConfirm }: {
  instance?: CPAInstancePayload
  isPending: boolean
  onConfirm: (serverID: string) => void
}) {
  const [confirmingSwitch, setConfirmingSwitch] = useState(false)
  if (instance?.state !== "mismatch" || !instance.bound_server_id) {
    return null
  }
  const observed = instance.observed_server_id
  const bound = instance.bound_server_id

  return (
    <div role="alert" className="rounded-lg border border-red-500/30 bg-red-500/5 p-4">
      <p className="flex items-center gap-2 text-sm font-semibold text-red-700">
        <AlertTriangle className="h-4 w-4 shrink-0" aria-hidden="true" />
        A different CPA instance is answering
      </p>
      <p className="mt-2 text-xs text-muted-foreground">
        This database belongs to CPA <ServerIDText serverID={bound} />, but{" "}
        {observed ? <>CPA <ServerIDText serverID={observed} /></> : "a CPA without server identity (before v8.1.0)"} responded
        {instance.mismatch_at ? ` at ${formatDate(instance.mismatch_at)}` : ""}. Usage ingestion and CPA reads are paused so
        the two instances' data is not mixed.
      </p>
      {observed ? (
        <p className="mt-2 text-xs text-muted-foreground">
          If this appears after every CPA restart, CPA cannot persist its server ID (read-only or non-persistent config).
          Set <code className="font-mono">server.server-id: {bound}</code> in CPA's config, restart CPA, then keep the
          binding.
        </p>
      ) : null}
      {confirmingSwitch && observed ? (
        <div className="mt-3 space-y-2">
          <p className="text-xs text-red-700">
            Switching keeps existing history and records new usage from <ServerIDText serverID={observed} /> into the same
            database. Use this only when it is the same deployment with a new identity, such as a CPA whose config is read-only.
          </p>
          <div className="flex flex-wrap gap-2">
            <Button size="sm" variant="outline" disabled={isPending} onClick={() => onConfirm(observed)}>
              {isPending ? "Switching..." : "Confirm switch"}
            </Button>
            <Button size="sm" variant="outline" disabled={isPending} onClick={() => setConfirmingSwitch(false)}>
              Cancel
            </Button>
          </div>
        </div>
      ) : (
        <div className="mt-3 flex flex-wrap gap-2">
          <Button size="sm" variant="outline" disabled={isPending} onClick={() => onConfirm(bound)}>
            Keep {shortServerID(bound)} and retry
          </Button>
          {observed ? (
            <Button size="sm" variant="outline" disabled={isPending} onClick={() => setConfirmingSwitch(true)}>
              Switch to {shortServerID(observed)}
            </Button>
          ) : null}
        </div>
      )}
    </div>
  )
}

export function CPAInstanceIdentity({ instance, isLoading, isError }: {
  instance?: CPAInstancePayload
  isLoading: boolean
  isError: boolean
}) {
  if (isLoading) {
    return <Skeleton className="h-20 w-full" />
  }
  const observation = deriveCPAInstanceObservation(isError ? undefined : instance)
  return (
    <div className="space-y-2">
      <Badge variant={observation.tone}>{observation.label}</Badge>
      <p className="text-xs text-muted-foreground">{observation.detail}</p>
      {instance?.bound_server_id ? (
        <p className="text-xs text-muted-foreground">
          Bound to <ServerIDText serverID={instance.bound_server_id} />
          {instance.bound_at ? ` since ${formatDate(instance.bound_at)}` : ""}
        </p>
      ) : null}
      {instance?.last_verified_at ? (
        <p className="text-xs text-muted-foreground">Last verified {formatDate(instance.last_verified_at)}</p>
      ) : null}
    </div>
  )
}

function isInstanceMismatchError(error: unknown): boolean {
  return error instanceof ApiError && error.status === 409
}

function useNow(intervalMs: number): Date {
  const [now, setNow] = useState(() => new Date())
  useEffect(() => {
    const timer = window.setInterval(() => setNow(new Date()), intervalMs)
    return () => window.clearInterval(timer)
  }, [intervalMs])
  return now
}

export function LiveConcurrency({ payload, isLoading, isError, isInstanceMismatch = false, now: fixedNow }: {
  payload?: CPAInFlightPayload
  isLoading: boolean
  isError: boolean
  isInstanceMismatch?: boolean
  /** Fixed clock for tests; the card otherwise ticks once a second on its own. */
  now?: Date
}) {
  const tickingNow = useNow(1_000)
  const now = fixedNow ?? tickingNow
  if (isLoading) {
    return <Skeleton className="h-24 w-full" />
  }
  if (isInstanceMismatch) {
    return <p className="text-xs text-muted-foreground">Paused: a different CPA instance is answering.</p>
  }
  if (isError || !payload) {
    return <p className="text-xs text-muted-foreground">Couldn't read in-flight requests from CPA.</p>
  }
  const observation = deriveInFlightObservation(payload)
  if (!observation.supported) {
    return <p className="text-xs text-muted-foreground">Requires CPA v8.0.70 or later.</p>
  }
  return (
    <div className="space-y-3">
      <div>
        <p className="text-2xl font-semibold tabular-nums">{observation.total}</p>
        <p className="text-xs text-muted-foreground">
          {observation.oldestStartedAt
            ? `Oldest running ${formatInFlightAge(observation.oldestStartedAt, now)}`
            : "No requests in flight"}
        </p>
      </div>
      {observation.providers.length > 0 ? (
        <ul className="space-y-1.5" aria-label="In-flight requests by provider">
          {observation.providers.map((entry) => (
            <li key={entry.provider} className="text-xs">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate">{entry.provider}</span>
                <span className="tabular-nums font-medium">{entry.count}</span>
              </div>
              <div className="mt-1 h-1 rounded-full bg-muted">
                <div className="h-1 rounded-full bg-terracotta-500" style={{ width: `${Math.round(entry.share * 100)}%` }} />
              </div>
            </li>
          ))}
        </ul>
      ) : null}
      <p className="text-[11px] text-muted-foreground">Observed {formatDate(payload.observed_at)} · refreshes every 5s</p>
    </div>
  )
}

function OperationsPage() {
  const { data: status, isLoading } = useStatus()
  const metrics = useMetrics()
  const { data: auth } = useAuth()
  const toast = useToast()
  const navigate = useNavigate()
  const syncMutation = useManualSync()
  const logoutMutation = useLogout()
  const cpaInstance = useCPAInstance()
  const cpaInFlight = useCPAInFlight()
  const confirmBinding = useConfirmCPAInstanceBinding()

  return (
    <div className="animate-slide-up mx-auto max-w-7xl space-y-6">
      <header>
        <h1 className="font-serif text-3xl font-semibold tracking-tight">
          Operations
        </h1>
      </header>

      <CPAInstanceMismatchBanner
        instance={cpaInstance.data}
        isPending={confirmBinding.isPending}
        onConfirm={(serverID) =>
          confirmBinding.mutate(serverID, {
            onSuccess: () =>
              toast.success(
                serverID === cpaInstance.data?.bound_server_id
                  ? "Kept current binding; retrying with that instance"
                  : "Switched binding to the new CPA instance",
              ),
            onError: (err: Error) => toast.error(err.message || "Couldn't update CPA instance binding"),
          })
        }
      />

      <div className="grid gap-6 lg:grid-cols-[1fr_360px]">
        <Card>
          <CardHeader className="flex flex-row items-start justify-between gap-4">
            <div>
              <CardTitle>Operational Status</CardTitle>
              <CardDescription>Sync and rollup</CardDescription>
            </div>
            <Badge variant={status?.sync_running ? "amber" : "green"}>
              {status?.sync_running ? "Running" : "Idle"}
            </Badge>
          </CardHeader>
          <CardContent>
            {isLoading ? (
              <Skeleton className="h-36 w-full" />
            ) : (
              <div className="space-y-5">
                <div className="flex items-start gap-3">
                  <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-terracotta-500/10 text-terracotta-700">
                    <RefreshCw className="h-5 w-5" />
                  </div>
                  <div className="min-w-0">
                    <p className="text-sm font-semibold">
                      {syncStatusLabel(status?.last_status)}
                    </p>
                    <p className="mt-1 text-xs text-muted-foreground">
                      {status?.last_run_at ? formatDate(status.last_run_at) : "Never synced"}
                    </p>
                  </div>
                </div>

                {(status?.last_error || status?.last_warning) && (
                  <div className="space-y-2">
                    {status.last_error && (
                      <p className="rounded-lg border border-red-500/20 bg-red-500/5 p-3 text-xs text-red-600">
                        {status.last_error}
                      </p>
                    )}
                    {status.last_warning && (
                      <p className="rounded-lg border border-amber-500/20 bg-amber-500/5 p-3 text-xs text-amber-700">
                        {status.last_warning}
                      </p>
                    )}
                  </div>
                )}

                <RollupCoverage status={status} />

                <IngestionObservations
                  metrics={metrics.data}
                  isLoading={metrics.isLoading}
                  isError={metrics.isError}
                />

                <Button
                  variant="outline"
                  disabled={syncMutation.isPending || status?.sync_running}
                  onClick={() =>
                    syncMutation.mutate(undefined, {
                      onSuccess: () => toast.success("Sync triggered"),
                      onError: (err: Error) => toast.error(err.message || "Sync failed"),
                    })
                  }
                >
                  {syncMutation.isPending ? "Syncing..." : "Sync now"}
                </Button>
              </div>
            )}
          </CardContent>
        </Card>

        <div className="space-y-4">
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <Zap className="h-4 w-4 text-muted-foreground" />
                Live concurrency
              </CardTitle>
              <CardDescription>Requests CPA is serving now</CardDescription>
            </CardHeader>
            <CardContent>
              <LiveConcurrency
                payload={cpaInFlight.data}
                isLoading={cpaInFlight.isLoading}
                isError={cpaInFlight.isError}
                isInstanceMismatch={cpaInstance.data?.state === "mismatch" || isInstanceMismatchError(cpaInFlight.error)}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <Fingerprint className="h-4 w-4 text-muted-foreground" />
                CPA instance
              </CardTitle>
              <CardDescription>Server identity guard</CardDescription>
            </CardHeader>
            <CardContent>
              <CPAInstanceIdentity
                instance={cpaInstance.data}
                isLoading={cpaInstance.isLoading}
                isError={cpaInstance.isError}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <Server className="h-4 w-4 text-muted-foreground" />
                Runtime
              </CardTitle>
              <CardDescription>Version and timezone</CardDescription>
            </CardHeader>
            <CardContent>
              {isLoading ? (
                <Skeleton className="h-20 w-full" />
              ) : (
                <>
                  <p className="text-sm font-semibold">{status?.version || "dev"}</p>
                  <Badge variant="outline" className="mt-3">
                    {status?.timezone || "Local timezone"}
                  </Badge>
                </>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <KeyRound className="h-4 w-4 text-muted-foreground" />
                Access
              </CardTitle>
            </CardHeader>
            <CardContent>
              <div className="flex items-center gap-2">
                {auth?.authenticated ? (
                  <CheckCircle2 className="h-4 w-4 text-emerald-600" />
                ) : (
                  <AlertCircle className="h-4 w-4 text-amber-600" />
                )}
                <p className="text-sm font-semibold">
                  {auth?.authenticated ? "Authenticated" : "Not authenticated"}
                </p>
              </div>
              <Button
                variant="outline"
                size="sm"
                className="mt-4"
                disabled={!auth?.authenticated || logoutMutation.isPending}
                onClick={() =>
                  logoutMutation.mutate(undefined, {
                    onSuccess: () => {
                      toast.success("Logged out")
                      navigate({ to: "/login" })
                    },
                    onError: () => toast.error("Logout failed"),
                  })
                }
              >
                {logoutMutation.isPending ? "Logging out..." : "Log out"}
              </Button>
            </CardContent>
          </Card>
        </div>
      </div>
    </div>
  )
}
