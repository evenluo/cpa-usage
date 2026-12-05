import { describe, expect, it } from "vitest"
import { normalizeReferenceSearch, resolveReferenceTab } from "./reference-tabs"

describe("reference tabs search", () => {
  it("keeps the alias tab out of the URL and drops unknown tabs", () => {
    expect(normalizeReferenceSearch({})).toEqual({})
    expect(normalizeReferenceSearch({ tab: "aliases" })).toEqual({})
    expect(normalizeReferenceSearch({ tab: "bogus" })).toEqual({})
    expect(normalizeReferenceSearch({ tab: "rates", extra: 1 })).toEqual({ tab: "rates" })
  })

  it("resolves any value to a known tab", () => {
    expect(resolveReferenceTab("rates")).toBe("rates")
    expect(resolveReferenceTab(undefined)).toBe("aliases")
    expect(resolveReferenceTab(3)).toBe("aliases")
  })
})
