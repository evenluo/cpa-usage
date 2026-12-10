/** Reference Data splits into two unrelated maintenance jobs. */
export const REFERENCE_TABS = ["aliases", "rates"] as const

export type ReferenceTab = (typeof REFERENCE_TABS)[number]

export const DEFAULT_REFERENCE_TAB: ReferenceTab = "aliases"

export function resolveReferenceTab(value: unknown): ReferenceTab {
  return REFERENCE_TABS.find((tab) => tab === value) ?? DEFAULT_REFERENCE_TAB
}

export interface ReferenceSearch {
  tab?: Exclude<ReferenceTab, typeof DEFAULT_REFERENCE_TAB>
}

/** Keeps the default tab out of the URL so `/reference` stays the canonical alias view. */
export function normalizeReferenceSearch(search: Record<string, unknown>): ReferenceSearch {
  return resolveReferenceTab(search.tab) === "rates" ? { tab: "rates" } : {}
}
