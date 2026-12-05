import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query"
import { apiFetch } from "@/lib/api"
import type { PriceSyncPreview, PriceSyncSource, PricingPayload, PricingEntry, UsedModelsPayload } from "@/types/api"

export function usePricing() {
  return useQuery({
    queryKey: ["pricing"],
    queryFn: async () => {
      const [pricing, used] = await Promise.all([
        apiFetch<PricingPayload>("/pricing"),
        apiFetch<UsedModelsPayload>("/models/used"),
      ])
      return { pricing: pricing.pricing ?? [], usedModels: used.models ?? [] }
    },
    staleTime: 60_000,
  })
}

function putPricing(entry: PricingEntry) {
  return apiFetch<PricingEntry>("/pricing", {
    method: "PUT",
    body: JSON.stringify({
      model: entry.model,
      prompt_price_per_1m: entry.prompt_price_per_1m,
      completion_price_per_1m: entry.completion_price_per_1m,
      cache_price_per_1m: entry.cache_price_per_1m,
      cache_write_price_per_1m: entry.cache_write_price_per_1m,
      cache_write_1h_price_per_1m: entry.cache_write_1h_price_per_1m,
      priority: entry.priority,
      flex: entry.flex,
    }),
  })
}

export function useSavePricing() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: putPricing,
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["pricing"] })
      qc.invalidateQueries({ queryKey: ["analytics"] })
    },
  })
}

/** Fetches a read-only catalog diff; nothing is stored until rows are applied. */
export function usePriceSyncPreview() {
  return useMutation({
    mutationFn: (source: PriceSyncSource) =>
      apiFetch<PriceSyncPreview>(`/pricing/sync/preview?source=${encodeURIComponent(source)}`),
  })
}

export interface PriceSyncApplyResult {
  applied: string[]
  failed: Array<{ model: string; error: string }>
}

/** Saves the confirmed proposed rates one model at a time through PUT /pricing. */
export function useApplyPriceSync() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (entries: PricingEntry[]): Promise<PriceSyncApplyResult> => {
      const result: PriceSyncApplyResult = { applied: [], failed: [] }
      for (const entry of entries) {
        try {
          await putPricing(entry)
          result.applied.push(entry.model)
        } catch (error) {
          result.failed.push({ model: entry.model, error: error instanceof Error ? error.message : String(error) })
        }
      }
      return result
    },
    onSettled: () => {
      qc.invalidateQueries({ queryKey: ["pricing"] })
      qc.invalidateQueries({ queryKey: ["analytics"] })
    },
  })
}
