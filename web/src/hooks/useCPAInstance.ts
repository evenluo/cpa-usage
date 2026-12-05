import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { apiFetch } from "@/lib/api"
import type { CPAInFlightPayload, CPAInstancePayload } from "@/types/api"

export const CPA_INSTANCE_QUERY_KEY = ["cpa", "instance"] as const
export const CPA_IN_FLIGHT_QUERY_KEY = ["cpa", "in-flight"] as const

/** Live concurrency changes by the second; poll while the operations page is open. */
export const CPA_IN_FLIGHT_REFRESH_MS = 5_000

export function useCPAInstance() {
  return useQuery({
    queryKey: CPA_INSTANCE_QUERY_KEY,
    queryFn: () => apiFetch<CPAInstancePayload>("/cpa/instance"),
    refetchInterval: 30_000,
    staleTime: 10_000,
  })
}

export function useCPAInFlight() {
  return useQuery({
    queryKey: CPA_IN_FLIGHT_QUERY_KEY,
    queryFn: () => apiFetch<CPAInFlightPayload>("/cpa/in-flight"),
    refetchInterval: CPA_IN_FLIGHT_REFRESH_MS,
    refetchIntervalInBackground: false,
    staleTime: 0,
    retry: false,
  })
}

export function useConfirmCPAInstanceBinding() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (serverID: string) =>
      apiFetch<CPAInstancePayload>("/cpa/instance/binding", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ server_id: serverID }),
      }),
    onSuccess: (instance) => {
      qc.setQueryData(CPA_INSTANCE_QUERY_KEY, instance)
    },
    onSettled: () => {
      qc.invalidateQueries({ queryKey: CPA_INSTANCE_QUERY_KEY })
      qc.invalidateQueries({ queryKey: ["status"] })
    },
  })
}
