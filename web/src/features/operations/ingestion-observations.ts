import type { IngestionStatusPayload, StatusPayload } from "@/types/api"

/** Ingestion counters plus the poller lifecycle, both read from /status. */
export type IngestionView = IngestionStatusPayload & {
  poller_running?: boolean
  poller_sync_running?: boolean
}

export function ingestionView(status: StatusPayload): IngestionView {
  return { ...status.ingestion, poller_running: status.running, poller_sync_running: status.sync_running }
}

export interface IngestionObservations {
  backlog: { label: string; detail: string }
  lastProcessed: { label: string; detail: string; observedAt?: string }
  processingRate: { label: string; detail: string }
  runtime: { label: string; detail: string }
}

function countLabel(value: number | undefined): string {
  return value === undefined ? "—" : value.toLocaleString()
}

function processedVolumeDetail(metrics: IngestionView): string {
  if (metrics.redis_events_processed_total === undefined) {
    return "No volume yet"
  }
  const events = metrics.redis_events_processed_total.toLocaleString()
  if (metrics.redis_events_processed_batches_total === undefined) {
    return `${events} events`
  }
  return `${events} events in ${metrics.redis_events_processed_batches_total.toLocaleString()} batches`
}

export function deriveIngestionObservations(metrics: IngestionView): IngestionObservations {
  const dbUnavailable = metrics.db_unavailable === true
  const rate = metrics.redis_events_processing_rate_per_minute

  return {
    backlog: metrics.redis_inbox_pending !== undefined
      ? {
          label: countLabel(metrics.redis_inbox_pending),
          detail: dbUnavailable
            ? "Pending in inbox · DB unavailable"
            : "Pending in inbox",
        }
      : dbUnavailable
        ? { label: "Unavailable", detail: "Couldn't read inbox" }
        : { label: "—", detail: "No inbox reading" },
    lastProcessed: metrics.redis_events_last_processed_at
      ? { label: metrics.redis_events_last_processed_at, observedAt: metrics.redis_events_last_processed_at, detail: "Last processed batch" }
      : { label: "Never", detail: "No batches yet" },
    processingRate: rate === undefined
      ? { label: "—", detail: `${processedVolumeDetail(metrics)}` }
      : { label: `${rate.toLocaleString(undefined, { maximumFractionDigits: 1 })} events/min`, detail: `${processedVolumeDetail(metrics)}` },
    runtime: metrics.poller_running !== true
      ? metrics.poller_running === false
        ? { label: "Stopped", detail: "Poller stopped" }
        : { label: "Unavailable", detail: "State unknown" }
      : metrics.poller_sync_running === true
        ? { label: "Active", detail: "Syncing" }
        : { label: "Idle", detail: "Waiting for next poll" },
  }
}
