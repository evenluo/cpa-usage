import { useQuery } from "@tanstack/react-query"
import { apiFetch } from "@/lib/api"
import type { AnalyticsCoreResponse, AnalyticsHeatmapResponse, TimeRange, TimeGranularity } from "@/types/api"

function rangeParam(range: TimeRange): string {
  switch (range) {
    case "today": return "today"
    case "yesterday": return "yesterday"
    case "24h": return "24h"
    case "7d": return "7d"
    case "30d": return "30d"
  }
}

export function buildAnalyticsCorePath(
  range: TimeRange,
  granularity: TimeGranularity,
  provider: string,
): string {
  return buildAnalyticsPath("/analytics/core", range, granularity, provider)
}

export function buildAnalyticsHeatmapPath(
  range: TimeRange,
  granularity: TimeGranularity,
  provider: string,
): string {
  return buildAnalyticsPath("/analytics/heatmap", range, granularity, provider)
}

function buildAnalyticsPath(
  path: string,
  range: TimeRange,
  granularity: TimeGranularity,
  provider: string,
): string {
  const params = new URLSearchParams({
    range: rangeParam(range),
    granularity,
  })
  if (provider) params.set("provider", provider)
  return `${path}?${params.toString()}`
}

export function useAnalyticsCore(
  range: TimeRange,
  granularity: TimeGranularity,
  provider: string,
  refetchInterval: number | false = 60_000,
) {
  return useQuery({
    queryKey: ["analytics", "core", range, granularity, provider],
    queryFn: ({ signal }) =>
      apiFetch<AnalyticsCoreResponse>(buildAnalyticsCorePath(range, granularity, provider), { signal }),
    staleTime: 60_000,
    refetchInterval: () => {
      if (refetchInterval === false) return false
      if (typeof document !== "undefined" && document.visibilityState === "hidden") {
        return false
      }
      return refetchInterval
    },
  })
}

export function useAnalyticsHeatmap(
  range: TimeRange,
  granularity: TimeGranularity,
  provider: string,
  enabled = true,
) {
  return useQuery({
    queryKey: ["analytics", "heatmap", range, granularity, provider],
    queryFn: ({ signal }) =>
      apiFetch<AnalyticsHeatmapResponse>(buildAnalyticsHeatmapPath(range, granularity, provider), { signal }),
    enabled,
    staleTime: 60_000,
    refetchInterval: () => {
      if (typeof document !== "undefined" && document.visibilityState === "hidden") {
        return false
      }
      return 60_000
    },
  })
}
