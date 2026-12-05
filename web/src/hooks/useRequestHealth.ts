import { useQuery } from "@tanstack/react-query"
import { apiFetch } from "@/lib/api"
import type { RequestHealthResponse } from "@/types/api"

export function buildRequestHealthPath(range: string, provider: string): string {
  const params = new URLSearchParams({ range })
  if (provider) params.set("provider", provider)
  return `/usage/request-health?${params.toString()}`
}

export function useRequestHealth(range: string, provider: string, enabled = true) {
  return useQuery({
    queryKey: ["usage", "request-health", range, provider],
    queryFn: ({ signal }) => apiFetch<RequestHealthResponse>(buildRequestHealthPath(range, provider), { signal }),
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
