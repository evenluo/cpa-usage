import { act, cleanup, render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { useApplyPriceSync, usePriceSyncPreview, usePricing } from "@/hooks/usePricing"
import type { PriceSyncPreview, PricingEntry } from "@/types/api"
import { PriceSyncPanel } from "./price-sync-panel"

const toast = { success: vi.fn(), error: vi.fn() }
vi.mock("@/components/providers/toast-provider", () => ({ useToast: () => toast }))
vi.mock("@/hooks/usePricing", () => ({ usePriceSyncPreview: vi.fn(), useApplyPriceSync: vi.fn(), usePricing: vi.fn() }))

const entry = (model: string, prompt: number): PricingEntry => ({
  model, prompt_price_per_1m: prompt, completion_price_per_1m: 10, cache_price_per_1m: 0.1,
  cache_write_price_per_1m: null, cache_write_1h_price_per_1m: null, priority: null, flex: null,
})

const preview: PriceSyncPreview = {
  source: "litellm", fetched_at: "2026-12-05T08:00:00Z", catalog_models: 600,
  models: [
    { model: "gpt-5", status: "changed", catalog_key: "gpt-5", current: entry("gpt-5", 1), proposed: entry("gpt-5", 1.25), changed_fields: ["prompt_price_per_1m"], notes: [] },
    { model: "new-model", status: "new", catalog_key: "new-model", current: null, proposed: entry("new-model", 2), changed_fields: ["prompt_price_per_1m"], notes: [] },
    { model: "flagged", status: "new", catalog_key: "flagged", current: null, proposed: entry("flagged", 3), changed_fields: ["prompt_price_per_1m"], notes: ["catalog states no cache-read rate; cache uses the prompt rate"] },
    { model: "custom", status: "not_found", catalog_key: "", current: null, proposed: null, changed_fields: [], notes: [] },
  ],
}

let pricingVersion = { pricing: [] as PricingEntry[] }
const previewMutate = vi.fn()
const applyMutate = vi.fn()

beforeEach(() => {
  vi.clearAllMocks()
  pricingVersion = { pricing: [] }
  vi.mocked(usePricing).mockImplementation(() => ({ data: pricingVersion }) as unknown as ReturnType<typeof usePricing>)
  previewMutate.mockResolvedValue(preview)
  applyMutate.mockResolvedValue({ applied: ["new-model", "gpt-5"], failed: [] })
  vi.mocked(usePriceSyncPreview).mockReturnValue({ mutateAsync: previewMutate, isPending: false, isError: false, error: null } as unknown as ReturnType<typeof usePriceSyncPreview>)
  vi.mocked(useApplyPriceSync).mockReturnValue({ mutateAsync: applyMutate, isPending: false } as unknown as ReturnType<typeof useApplyPriceSync>)
})

afterEach(cleanup)

describe("PriceSyncPanel", () => {
  it("previews the chosen catalog and applies only confirmed rows", async () => {
    const user = userEvent.setup()
    const onApplied = vi.fn()
    render(<PriceSyncPanel onApplied={onApplied} />)

    await user.click(screen.getByRole("radio", { name: "models.dev" }))
    await user.click(screen.getByRole("button", { name: "Preview changes" }))
    expect(previewMutate).toHaveBeenCalledWith("models.dev")

    expect(screen.getByText("Prompt 1 → 1.25")).toBeInTheDocument()
    expect(screen.getByText(/cache uses the prompt rate/)).toBeInTheDocument()
    expect(screen.getByText("Not in catalog (set manually): custom")).toBeInTheDocument()
    expect(screen.getByRole("checkbox", { name: "Apply catalog rates to new-model" })).toBeChecked()
    expect(screen.getByRole("checkbox", { name: "Apply catalog rates to flagged" })).not.toBeChecked()
    expect(screen.getByRole("checkbox", { name: "Apply catalog rates to gpt-5" })).not.toBeChecked()

    await user.click(screen.getByRole("button", { name: "Apply 1 selected" }))
    expect(applyMutate).toHaveBeenCalledWith([preview.models[1].proposed])

    await user.click(screen.getByRole("button", { name: "Preview changes" }))
    await user.click(screen.getByRole("checkbox", { name: "Apply catalog rates to gpt-5" }))
    await user.click(screen.getByRole("button", { name: "Apply 2 selected" }))
    expect(applyMutate).toHaveBeenLastCalledWith([preview.models[0].proposed, preview.models[1].proposed])
    expect(toast.success).toHaveBeenCalledWith("Saved 2 cost rates")
    expect(onApplied).toHaveBeenCalledWith(["new-model", "gpt-5"])
  })

  it("selects all, all new or all changed rows from the header", async () => {
    const user = userEvent.setup()
    render(<PriceSyncPanel />)
    await user.click(screen.getByRole("button", { name: "Preview changes" }))

    const selectAll = screen.getByRole("checkbox", { name: "Select all catalog rows" })
    expect(selectAll).not.toBeChecked()
    expect((selectAll as HTMLInputElement).indeterminate).toBe(true)

    await user.click(selectAll)
    expect(screen.getByRole("button", { name: "Apply 3 selected" })).toBeInTheDocument()
    expect(selectAll).toBeChecked()
    await user.click(selectAll)
    expect(screen.getByRole("button", { name: "Apply 0 selected" })).toBeDisabled()

    await user.click(screen.getByRole("button", { name: "+ All changed (1)" }))
    expect(screen.getByRole("checkbox", { name: "Apply catalog rates to gpt-5" })).toBeChecked()
    expect(screen.getByRole("checkbox", { name: "Apply catalog rates to new-model" })).not.toBeChecked()
    await user.click(screen.getByRole("button", { name: "+ All new (2)" }))
    expect(screen.getByRole("checkbox", { name: "Apply catalog rates to flagged" })).toBeChecked()
    expect(screen.getByRole("button", { name: "Apply 3 selected" })).toBeInTheDocument()
  })

  it("drops a preview response that arrives after the source switched", async () => {
    const user = userEvent.setup()
    let resolve: (value: PriceSyncPreview) => void = () => {}
    previewMutate.mockReturnValueOnce(new Promise<PriceSyncPreview>((done) => { resolve = done }))
    render(<PriceSyncPanel />)

    await user.click(screen.getByRole("button", { name: "Preview changes" }))
    await user.click(screen.getByRole("radio", { name: "models.dev" }))
    await act(async () => resolve(preview))
    expect(screen.queryByRole("button", { name: /Apply/ })).not.toBeInTheDocument()
  })

  it("drops a preview when stored rates change or the source switches", async () => {
    const user = userEvent.setup()
    const { rerender } = render(<PriceSyncPanel />)
    await user.click(screen.getByRole("button", { name: "Preview changes" }))
    expect(screen.getByRole("button", { name: "Apply 1 selected" })).toBeInTheDocument()

    pricingVersion = { pricing: [entry("gpt-5", 9)] }
    rerender(<PriceSyncPanel />)
    expect(screen.getByText(/Cost rates changed since this preview/)).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /Apply/ })).not.toBeInTheDocument()

    await user.click(screen.getByRole("button", { name: "Preview changes" }))
    expect(screen.getByRole("button", { name: "Apply 1 selected" })).toBeInTheDocument()
    await user.click(screen.getByRole("radio", { name: "models.dev" }))
    expect(screen.queryByRole("button", { name: /Apply/ })).not.toBeInTheDocument()
  })
})
