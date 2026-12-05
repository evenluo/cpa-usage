import { describe, expect, it } from "vitest"
import { deriveCPAInstanceObservation, deriveInFlightObservation, formatInFlightAge, shortServerID } from "./cpa-instance"

describe("deriveCPAInstanceObservation", () => {
  it("distinguishes verified, mismatch, unsupported and pending states", () => {
    expect(deriveCPAInstanceObservation({ state: "verified", bound_server_id: "a" }).tone).toBe("green")
    expect(deriveCPAInstanceObservation({ state: "mismatch", bound_server_id: "a", observed_server_id: "b" })).toMatchObject({ tone: "red", label: "Different instance" })
    expect(deriveCPAInstanceObservation({ state: "unsupported" }).detail).toContain("v8.1.0")
    expect(deriveCPAInstanceObservation({ state: "pending", last_probe_error: "refused" }).detail).toContain("Couldn't reach")
    expect(deriveCPAInstanceObservation(undefined).label).toBe("Unavailable")
  })
})

describe("deriveInFlightObservation", () => {
  it("keeps unsupported distinct from zero", () => {
    const unsupported = deriveInFlightObservation({ supported: false, in_flight: 0, by_provider: [], observed_at: "2026-12-05T06:30:00Z" })
    expect(unsupported.total).toBe("—")
    const idle = deriveInFlightObservation({ supported: true, in_flight: 0, by_provider: [], observed_at: "2026-12-05T06:30:00Z", oldest_started_at: "2026-12-05T06:00:00Z" })
    expect(idle.total).toBe("0")
    expect(idle.oldestStartedAt).toBeUndefined()
  })

  it("derives provider shares and drops idle providers", () => {
    const observation = deriveInFlightObservation({
      supported: true,
      in_flight: 4,
      by_provider: [{ provider: "claude", in_flight: 3 }, { provider: "codex", in_flight: 1 }, { provider: "gemini", in_flight: 0 }],
      observed_at: "2026-12-05T06:30:00Z",
      oldest_started_at: "2026-12-05T06:29:00Z",
    })
    expect(observation.providers).toEqual([
      { provider: "claude", count: "3", share: 0.75 },
      { provider: "codex", count: "1", share: 0.25 },
    ])
    expect(observation.oldestStartedAt).toBe("2026-12-05T06:29:00Z")
  })
})

describe("formatting helpers", () => {
  it("formats ages and server ids compactly", () => {
    const now = new Date("2026-12-05T07:31:05Z")
    expect(formatInFlightAge("2026-12-05T07:31:00Z", now)).toBe("5s")
    expect(formatInFlightAge("2026-12-05T07:29:00Z", now)).toBe("2m 5s")
    expect(formatInFlightAge("2026-12-05T05:00:00Z", now)).toBe("2h 31m")
    expect(shortServerID("20fb88e4-73ab-44db-b5b5-4e7120ba3368")).toBe("20fb88e4")
    expect(shortServerID(undefined)).toBe("—")
  })
})
