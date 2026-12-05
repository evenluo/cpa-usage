import { describe, expect, it } from "vitest"
import { normalizeDashboardSearch, resolveDashboardTab } from "./dashboard-tabs"

describe("dashboard tabs", () => {
  it("resolves known tabs and falls back to usage", () => {
    expect(resolveDashboardTab("health")).toBe("health")
    expect(resolveDashboardTab("capacity")).toBe("capacity")
    expect(resolveDashboardTab("bogus")).toBe("usage")
    expect(resolveDashboardTab(3)).toBe("usage")
    expect(resolveDashboardTab(undefined)).toBe("usage")
  })

  it("keeps the default tab and unknown values out of the URL", () => {
    expect(normalizeDashboardSearch({ tab: "health" })).toEqual({ tab: "health" })
    expect(normalizeDashboardSearch({ tab: "capacity" })).toEqual({ tab: "capacity" })
    expect(normalizeDashboardSearch({ tab: "usage" })).toEqual({})
    expect(normalizeDashboardSearch({ tab: "bogus" })).toEqual({})
    expect(normalizeDashboardSearch({ tab: ["health"] })).toEqual({})
    expect(normalizeDashboardSearch({})).toEqual({})
  })
})
