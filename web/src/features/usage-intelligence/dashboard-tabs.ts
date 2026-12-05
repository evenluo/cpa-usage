/**
 * The Intelligence page splits its surfaces by time scope:
 * - usage: follows the selected time range (plus the fixed 30-day heatmap)
 * - health: fixed last-24h diagnostics
 * - capacity: live quota and concurrency
 */
export const DASHBOARD_TABS = ["usage", "health", "capacity"] as const

export type DashboardTab = (typeof DASHBOARD_TABS)[number]

export const DEFAULT_DASHBOARD_TAB: DashboardTab = "usage"

export function resolveDashboardTab(value: unknown): DashboardTab {
  return DASHBOARD_TABS.find((tab) => tab === value) ?? DEFAULT_DASHBOARD_TAB
}

export interface DashboardSearch {
  tab?: Exclude<DashboardTab, typeof DEFAULT_DASHBOARD_TAB>
}

/** Keeps the default tab out of the URL so `/` stays the canonical usage view. */
export function normalizeDashboardSearch(search: Record<string, unknown>): DashboardSearch {
  const tab = resolveDashboardTab(search.tab)
  return tab === "health" || tab === "capacity" ? { tab } : {}
}
