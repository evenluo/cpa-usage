import { describe, expect, it } from "vitest"
import type { PriceSyncModel, PricingEntry } from "@/types/api"
import {
  countPriceSyncStatuses,
  defaultPriceSyncSelection,
  describePriceSyncChanges,
  priceSyncFieldLabel,
  priceSyncSelectionState,
  selectedPriceSyncEntries,
  setPriceSyncRowsSelected,
} from "./price-sync"

const entry = (overrides: Partial<PricingEntry> = {}): PricingEntry => ({
  model: "gpt-5",
  prompt_price_per_1m: 1.25,
  completion_price_per_1m: 10,
  cache_price_per_1m: 0.125,
  cache_write_price_per_1m: null,
  cache_write_1h_price_per_1m: null,
  priority: null,
  flex: null,
  ...overrides,
})

const rows: PriceSyncModel[] = [
  {
    model: "gpt-5", status: "changed", catalog_key: "gpt-5",
    current: entry(),
    proposed: entry({ priority: { prompt_price_per_1m: 2.5, completion_price_per_1m: null, cache_price_per_1m: null, cache_write_price_per_1m: null } }),
    changed_fields: ["priority.prompt_price_per_1m"], notes: [],
  },
  { model: "new-model", status: "new", catalog_key: "new-model", current: null, proposed: entry({ model: "new-model" }), changed_fields: ["prompt_price_per_1m"], notes: [] },
  { model: "same", status: "unchanged", catalog_key: "same", current: entry({ model: "same" }), proposed: entry({ model: "same" }), changed_fields: [], notes: [] },
  { model: "missing", status: "not_found", catalog_key: "", current: null, proposed: null, changed_fields: [], notes: [] },
]

describe("price sync preview model", () => {
  it("preselects only unflagged new rates so stored rates are overwritten by opt-in", () => {
    expect([...defaultPriceSyncSelection(rows)]).toEqual(["new-model"])
    expect([...defaultPriceSyncSelection([{ ...rows[1], notes: ["matched case-insensitively"] }])]).toEqual([])
  })

  it("applies only checked new or changed rows with their proposed rates", () => {
    const entries = selectedPriceSyncEntries(rows, new Set(["gpt-5", "same", "missing"]))
    expect(entries).toEqual([rows[0].proposed])
  })

  it("labels changed fields including tier rates with from/to values", () => {
    expect(priceSyncFieldLabel("cache_write_1h_price_per_1m")).toBe("Cache write 1h")
    expect(priceSyncFieldLabel("flex.cache_price_per_1m")).toBe("Flex cache")
    expect(describePriceSyncChanges(rows[0])).toEqual([{ field: "priority.prompt_price_per_1m", label: "Priority prompt", from: null, to: 2.5 }])
    expect(countPriceSyncStatuses(rows)).toEqual({ new: 1, changed: 1, unchanged: 1, not_found: 1 })
  })

  it("selects all, or all of one status, among applicable rows only", () => {
    const all = setPriceSyncRowsSelected(rows, new Set(), true)
    expect([...all].sort()).toEqual(["gpt-5", "new-model"])
    expect(priceSyncSelectionState(rows, all)).toBe("all")
    expect([...setPriceSyncRowsSelected(rows, new Set(), true, "changed")]).toEqual(["gpt-5"])
    expect([...setPriceSyncRowsSelected(rows, new Set(), true, "new")]).toEqual(["new-model"])
    expect([...setPriceSyncRowsSelected(rows, all, false, "new")]).toEqual(["gpt-5"])
    expect(priceSyncSelectionState(rows, new Set(["new-model", "same"]))).toBe("some")
    expect(priceSyncSelectionState(rows, new Set(["same", "missing"]))).toBe("none")
    expect([...setPriceSyncRowsSelected(rows, all, false)]).toEqual([])
  })
})
