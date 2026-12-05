import type { CPAInFlightPayload, CPAInstancePayload } from "@/types/api"

export type BadgeTone = "green" | "amber" | "red" | "outline"

export interface CPAInstanceObservation {
  label: string
  tone: BadgeTone
  detail: string
}

/** Short form for display; the full UUID stays available in the title attribute. */
export function shortServerID(serverID?: string): string {
  if (!serverID) return "—"
  return serverID.length > 8 ? serverID.slice(0, 8) : serverID
}

export function deriveCPAInstanceObservation(instance?: CPAInstancePayload): CPAInstanceObservation {
  switch (instance?.state) {
    case "verified":
      return { label: "Verified", tone: "green", detail: "CPA identity matches this database" }
    case "mismatch":
      return {
        label: "Different instance",
        tone: "red",
        detail: instance.observed_server_id
          ? "Ingestion paused to avoid mixing data"
          : "A CPA without server identity answered; ingestion paused",
      }
    case "unsupported":
      return {
        label: "Not verifiable",
        tone: "outline",
        detail: "CPA before v8.1.0 has no server ID; not enforced",
      }
    case "pending":
      return {
        label: "Checking",
        tone: "outline",
        detail: instance.last_probe_error ? "Couldn't reach CPA to verify" : "Waiting for the first CPA response",
      }
    default:
      return { label: "Unavailable", tone: "outline", detail: "Couldn't load instance status" }
  }
}

export interface InFlightObservation {
  supported: boolean
  total: string
  providers: { provider: string; count: string; share: number }[]
  oldestStartedAt?: string
}

export function deriveInFlightObservation(payload: CPAInFlightPayload): InFlightObservation {
  const total = payload.in_flight
  return {
    supported: payload.supported,
    total: payload.supported ? total.toLocaleString() : "—",
    oldestStartedAt: payload.supported && total > 0 ? payload.oldest_started_at : undefined,
    providers: payload.supported
      ? payload.by_provider
          .filter((entry) => entry.in_flight > 0)
          .map((entry) => ({
            provider: entry.provider,
            count: entry.in_flight.toLocaleString(),
            share: total > 0 ? Math.min(1, entry.in_flight / total) : 0,
          }))
      : [],
  }
}

/** Age of the oldest in-flight request, in compact units; long-running streams are expected. */
export function formatInFlightAge(startedAt: string, now: Date): string {
  const seconds = Math.max(0, Math.floor((now.getTime() - new Date(startedAt).getTime()) / 1000))
  if (seconds < 60) return `${seconds}s`
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return `${minutes}m ${seconds % 60}s`
  const hours = Math.floor(minutes / 60)
  return `${hours}h ${minutes % 60}m`
}
