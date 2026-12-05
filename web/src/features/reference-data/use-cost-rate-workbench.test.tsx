import { act, renderHook } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { useToast } from "@/components/providers/toast-provider"
import { usePricing, useSavePricing } from "@/hooks/usePricing"
import type { PricingEntry } from "@/types/api"
import { costRateDraftFromEntry } from "./model"
import { useCostRateWorkbench } from "./use-cost-rate-workbench"

vi.mock("@/components/providers/toast-provider", () => ({ useToast: vi.fn() }))
vi.mock("@/hooks/usePricing", () => ({ usePricing: vi.fn(), useSavePricing: vi.fn() }))

const configuredPricing: PricingEntry = {
  model: "configured-model",
  prompt_price_per_1m: 1,
  completion_price_per_1m: 2,
  cache_price_per_1m: 0.5,
  cache_write_price_per_1m: null,
  cache_write_1h_price_per_1m: null,
  priority: null,
  flex: null,
}

const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }
const savePricing = { mutateAsync: vi.fn() }
const retry = vi.fn()

function mockPricing(query: object = {}) {
  vi.mocked(useToast).mockReturnValue(toast)
  vi.mocked(usePricing).mockReturnValue({
    data: { pricing: [configuredPricing], usedModels: ["missing-model", "configured-model"] },
    isLoading: false,
    error: null,
    refetch: retry,
    ...query,
  } as never)
  vi.mocked(useSavePricing).mockReturnValue(savePricing as never)
}

describe("useCostRateWorkbench", () => {
  beforeEach(() => mockPricing())
  afterEach(() => vi.clearAllMocks())

  it("lists missing models first and filters by search and missing rate", () => {
    const { result } = renderHook(() => useCostRateWorkbench())

    expect(result.current.models).toEqual(["missing-model", "configured-model"])
    expect(result.current.missingCount).toBe(1)
    act(() => result.current.setFilter("missing"))
    expect(result.current.models).toEqual(["missing-model"])
    act(() => {
      result.current.setFilter("all")
      result.current.setQuery("config")
    })
    expect(result.current.models).toEqual(["configured-model"])
    expect(result.current.allModels).toHaveLength(2)
  })

  it("reports load failure, empty data and refresh failure distinctly", () => {
    mockPricing({ data: undefined, error: new Error("boom") })
    const failed = renderHook(() => useCostRateWorkbench())
    expect(failed.result.current.read.status).toBe("error")
    expect(failed.result.current.missingCount).toBeUndefined()
    failed.result.current.read.retry()
    expect(retry).toHaveBeenCalledOnce()

    mockPricing({ data: { pricing: [], usedModels: [] } })
    expect(renderHook(() => useCostRateWorkbench()).result.current.read.status).toBe("empty")

    mockPricing({ error: new Error("refresh") })
    const stale = renderHook(() => useCostRateWorkbench()).result.current.read
    expect(stale.status).toBe("ready")
    expect(stale.refreshError).toBeInstanceOf(Error)
  })

  it("opens and closes one model editor", () => {
    const { result } = renderHook(() => useCostRateWorkbench())

    act(() => result.current.openEditor("missing-model"))
    expect(result.current.editingModel).toBe("missing-model")
    act(() => result.current.closeEditor())
    expect(result.current.editingModel).toBeNull()
  })

  it("ignores a late close for a model that is no longer open", () => {
    const { result } = renderHook(() => useCostRateWorkbench())

    act(() => result.current.openEditor("configured-model"))
    act(() => result.current.closeEditor("missing-model"))
    expect(result.current.editingModel).toBe("configured-model")
    act(() => result.current.closeEditor("configured-model"))
    expect(result.current.editingModel).toBeNull()
  })

  it("rejects incomplete or negative drafts without saving", async () => {
    const { result } = renderHook(() => useCostRateWorkbench())
    const empty = costRateDraftFromEntry(undefined)

    await act(async () => {
      expect(await result.current.saveRate("missing-model", empty)).toBe(false)
    })
    expect(toast.error).toHaveBeenCalledWith("Enter prompt, completion and cache rates")
    await act(async () => {
      expect(await result.current.saveRate("missing-model", { ...empty, prompt: "-1", completion: "1", cache: "1" })).toBe(false)
    })
    expect(toast.error).toHaveBeenCalledWith("Rates must be non-negative numbers")
    expect(savePricing.mutateAsync).not.toHaveBeenCalled()
  })

  it("saves a valid draft and reports a failed save", async () => {
    savePricing.mutateAsync.mockResolvedValueOnce(configuredPricing).mockRejectedValueOnce(new Error("nope"))
    const { result } = renderHook(() => useCostRateWorkbench())
    const draft = { ...costRateDraftFromEntry(configuredPricing), prompt: "3", priorityPrompt: "6" }

    await act(async () => {
      expect(await result.current.saveRate("configured-model", draft)).toBe(true)
    })
    expect(savePricing.mutateAsync).toHaveBeenCalledWith(expect.objectContaining({
      model: "configured-model",
      prompt_price_per_1m: 3,
      priority: { prompt_price_per_1m: 6, completion_price_per_1m: null, cache_price_per_1m: null, cache_write_price_per_1m: null },
      flex: null,
    }))
    expect(toast.success).toHaveBeenCalledWith("configured-model cost rate saved")

    await act(async () => {
      expect(await result.current.saveRate("configured-model", draft)).toBe(false)
    })
    expect(toast.error).toHaveBeenCalledWith("Failed to save cost rate")
    expect(result.current.saving).toBe(false)
  })
})
