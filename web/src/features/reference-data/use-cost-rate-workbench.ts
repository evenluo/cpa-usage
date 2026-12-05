import { useCallback, useMemo, useState } from "react"
import { useToast } from "@/components/providers/toast-provider"
import { usePricing, useSavePricing } from "@/hooks/usePricing"
import type { PricingEntry } from "@/types/api"
import {
  buildCostRateModels,
  buildCostRateSaveCommand,
  buildPricingMap,
  countMissingCostRates,
  filterCostRateModels,
  type CostRateDraft,
  type CostRateFilter,
} from "./model"
import { buildReferenceReadState, type ReferenceReadState } from "./read-state"

export interface UseCostRateWorkbenchResult {
  read: ReferenceReadState
  /** Every used or priced model, missing rates first. */
  allModels: string[]
  /** allModels after search and filter. */
  models: string[]
  pricingMap: Map<string, PricingEntry>
  missingCount?: number
  query: string
  setQuery: (query: string) => void
  filter: CostRateFilter
  setFilter: (filter: CostRateFilter) => void
  editingModel: string | null
  openEditor: (model: string) => void
  /** Closes the editor; with a model, only if that model is still the one open. */
  closeEditor: (model?: string) => void
  /** Validates and saves one model's rates. Resolves true when saved. */
  saveRate: (model: string, draft: CostRateDraft) => Promise<boolean>
  saving: boolean
}

/** Owns Cost Rate state: the read-only table's search/filter and the single model editor. */
export function useCostRateWorkbench(): UseCostRateWorkbenchResult {
  const pricingQuery = usePricing()
  const savePricing = useSavePricing()
  const toast = useToast()
  const [query, setQuery] = useState("")
  const [filter, setFilter] = useState<CostRateFilter>("all")
  const [editingModel, setEditingModel] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const { data } = pricingQuery
  const closeEditor = useCallback(
    (model?: string) => setEditingModel((current) => (model === undefined || current === model ? null : current)),
    [],
  )

  const pricing = useMemo(() => data?.pricing ?? [], [data?.pricing])
  const pricingMap = useMemo(() => buildPricingMap(pricing), [pricing])
  const allModels = useMemo(() => buildCostRateModels(data?.usedModels ?? [], pricing), [data?.usedModels, pricing])
  const models = useMemo(() => filterCostRateModels(allModels, pricingMap, query, filter), [allModels, pricingMap, query, filter])

  const read = buildReferenceReadState({
    data,
    isLoading: pricingQuery.isLoading,
    error: pricingQuery.error,
    isEmpty: () => allModels.length === 0,
    retry: () => void pricingQuery.refetch(),
  })

  async function saveRate(model: string, draft: CostRateDraft): Promise<boolean> {
    const command = buildCostRateSaveCommand(model, draft)
    if (!command.valid) {
      toast.error(command.reason === "missing" ? "Enter prompt, completion and cache rates" : "Rates must be non-negative numbers")
      return false
    }
    setSaving(true)
    try {
      await savePricing.mutateAsync(command.payload)
      toast.success(`${model} cost rate saved`)
      return true
    } catch {
      toast.error("Failed to save cost rate")
      return false
    } finally {
      setSaving(false)
    }
  }

  return {
    read,
    allModels,
    models,
    pricingMap,
    missingCount: data === undefined ? undefined : countMissingCostRates(allModels, pricingMap),
    query,
    setQuery,
    filter,
    setFilter,
    editingModel,
    openEditor: setEditingModel,
    closeEditor,
    saveRate,
    saving,
  }
}
