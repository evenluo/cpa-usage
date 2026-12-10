import type { PriceSyncModel, PricingEntry, ServiceTierPrices } from "@/types/api"

export const PRICE_SYNC_SOURCES = [
  { value: "litellm", label: "LiteLLM", description: "Includes priority/flex and 1h cache-write rates" },
  { value: "models.dev", label: "models.dev", description: "Standard and cache rates only" },
] as const

const FIELD_LABELS: Record<string, string> = {
  prompt_price_per_1m: "Prompt",
  completion_price_per_1m: "Completion",
  cache_price_per_1m: "Cache",
  cache_write_price_per_1m: "Cache write",
  cache_write_1h_price_per_1m: "Cache write 1h",
}

export function priceSyncFieldLabel(field: string): string {
  const [tier, rate] = field.includes(".") ? field.split(".", 2) : ["", field]
  const label = FIELD_LABELS[rate] ?? rate
  if (tier === "priority") return `Priority ${label.toLowerCase()}`
  if (tier === "flex") return `Flex ${label.toLowerCase()}`
  return label
}

function readPriceField(entry: PricingEntry | null, field: string): number | null {
  if (!entry) return null
  if (field.startsWith("priority.") || field.startsWith("flex.")) {
    const [tier, rate] = field.split(".", 2) as ["priority" | "flex", keyof ServiceTierPrices]
    return entry[tier]?.[rate] ?? null
  }
  const value = entry[field as keyof PricingEntry]
  return typeof value === "number" ? value : null
}

export interface PriceSyncChange {
  field: string
  label: string
  from: number | null
  to: number | null
}

export function describePriceSyncChanges(row: PriceSyncModel): PriceSyncChange[] {
  return row.changed_fields.map((field) => ({
    field,
    label: priceSyncFieldLabel(field),
    from: readPriceField(row.current, field),
    to: readPriceField(row.proposed, field),
  }))
}

export function isPriceSyncApplicable(row: PriceSyncModel): boolean {
  return row.proposed !== null && (row.status === "new" || row.status === "changed")
}

/**
 * New rates without notes are preselected; changes to stored (possibly
 * manual) rates and rows the server flagged start unselected so the operator
 * opts in to each.
 */
export function defaultPriceSyncSelection(rows: PriceSyncModel[]): Set<string> {
  return new Set(
    rows.filter((row) => row.status === "new" && row.proposed !== null && row.notes.length === 0).map((row) => row.model),
  )
}

export function selectedPriceSyncEntries(rows: PriceSyncModel[], selected: Set<string>): PricingEntry[] {
  return rows
    .filter((row) => selected.has(row.model) && isPriceSyncApplicable(row))
    .map((row) => row.proposed as PricingEntry)
}

export function countPriceSyncStatuses(rows: PriceSyncModel[]): Record<PriceSyncModel["status"], number> {
  const counts = { new: 0, changed: 0, unchanged: 0, not_found: 0 }
  for (const row of rows) counts[row.status] += 1
  return counts
}

export type PriceSyncSelectionState = "none" | "some" | "all"

/** How much of the applicable (new or changed) rows is checked, for a tri-state select-all box. */
export function priceSyncSelectionState(rows: PriceSyncModel[], selected: Set<string>): PriceSyncSelectionState {
  const applicable = rows.filter(isPriceSyncApplicable)
  const checked = applicable.filter((row) => selected.has(row.model)).length
  if (checked === 0) return "none"
  return checked === applicable.length ? "all" : "some"
}

/** Checks every applicable row, or only those with one status; unchecks them all when `checked` is false. */
export function setPriceSyncRowsSelected(
  rows: PriceSyncModel[],
  selected: Set<string>,
  checked: boolean,
  status?: "new" | "changed",
): Set<string> {
  const next = new Set(selected)
  for (const row of rows) {
    if (!isPriceSyncApplicable(row) || (status && row.status !== status)) continue
    if (checked) next.add(row.model)
    else next.delete(row.model)
  }
  return next
}
