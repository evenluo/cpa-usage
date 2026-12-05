import { cleanup, render, screen, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { useCostRateWorkbench, type UseCostRateWorkbenchResult } from "@/features/reference-data/use-cost-rate-workbench"
import { useKeyAliasWorkbench, type UseKeyAliasWorkbenchResult } from "@/features/reference-data/use-key-alias-workbench"
import type { ReferenceKeyRow } from "@/features/reference-data/model"
import type { PricingEntry } from "@/types/api"
import { ReferencePage } from "./reference.lazy"

vi.mock("@tanstack/react-router", () => ({
  createLazyFileRoute: () => (config: unknown) => config,
  useNavigate: vi.fn(),
  useSearch: vi.fn(),
}))
vi.mock("@/components/reference/price-sync-panel", () => ({
  PriceSyncPanel: () => <div data-testid="price-sync-panel" />,
}))
vi.mock("@/features/reference-data/use-key-alias-workbench", () => ({ useKeyAliasWorkbench: vi.fn() }))
vi.mock("@/features/reference-data/use-cost-rate-workbench", () => ({ useCostRateWorkbench: vi.fn() }))

const row = (overrides: Partial<ReferenceKeyRow>): ReferenceKeyRow => ({
  id: "sk-alpha",
  alias: "",
  displayName: "",
  name: "",
  identity: "sk-a…pha",
  provider: "codex",
  type: "api-key",
  auth_type_name: "apikey",
  total_tokens: 17,
  canonical_valid_attempts: 1,
  total_cost: 1.5,
  cost_available: true,
  last_used_at: null,
  ...overrides,
})

const named = row({ id: "sk-alpha", alias: "Cursor", identity: "sk-a…pha" })
const unnamed = row({ id: "sk-beta", alias: "", identity: "sk-b…eta" })

function aliasWorkbench(overrides: Partial<UseKeyAliasWorkbenchResult> = {}): UseKeyAliasWorkbenchResult {
  return {
    scope: "api-key",
    selectScope: vi.fn(),
    query: "",
    setQuery: vi.fn(),
    filter: "all",
    setFilter: vi.fn(),
    summaries: { "api-key": { total: 2, unnamed: 1 }, account: { total: 0, unnamed: 0 } },
    unnamedTotal: 1,
    read: { status: "ready", retry: vi.fn() },
    rows: [named, unnamed],
    aliasUses: new Map([["cursor", 1]]),
    editingId: null,
    startEdit: vi.fn(),
    cancelEdit: vi.fn(),
    commitEdit: vi.fn(async () => true),
    clearAlias: vi.fn(async () => true),
    pendingId: null,
    ...overrides,
  }
}

const stored: PricingEntry = {
  model: "gpt-5",
  prompt_price_per_1m: 1.25,
  completion_price_per_1m: 10,
  cache_price_per_1m: 0.125,
  cache_write_price_per_1m: null,
  cache_write_1h_price_per_1m: null,
  priority: { prompt_price_per_1m: 2.5, completion_price_per_1m: null, cache_price_per_1m: null, cache_write_price_per_1m: null },
  flex: null,
}

function rateWorkbench(overrides: Partial<UseCostRateWorkbenchResult> = {}): UseCostRateWorkbenchResult {
  return {
    read: { status: "ready", retry: vi.fn() },
    allModels: ["new-model", "gpt-5"],
    models: ["new-model", "gpt-5"],
    pricingMap: new Map([["gpt-5", stored]]),
    missingCount: 1,
    query: "",
    setQuery: vi.fn(),
    filter: "all",
    setFilter: vi.fn(),
    editingModel: null,
    openEditor: vi.fn(),
    closeEditor: vi.fn(),
    saveRate: vi.fn(async () => true),
    saving: false,
    ...overrides,
  }
}

beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(useKeyAliasWorkbench).mockReturnValue(aliasWorkbench())
  vi.mocked(useCostRateWorkbench).mockReturnValue(rateWorkbench())
})

afterEach(cleanup)

describe("ReferencePage tabs", () => {
  it("shows the alias tab by default with the missing-rate count on the Cost rates tab", async () => {
    const onSelectTab = vi.fn()
    render(<ReferencePage tab="aliases" onSelectTab={onSelectTab} />)

    expect(screen.getByRole("tab", { name: "Aliases" })).toHaveAttribute("aria-selected", "true")
    expect(screen.getByRole("tab", { name: /^Cost rates\s*1$/ })).toHaveAttribute("aria-selected", "false")
    expect(screen.getByRole("region", { name: "Key aliases" })).toBeInTheDocument()
    expect(screen.queryByRole("region", { name: "Cost rates" })).not.toBeInTheDocument()

    await userEvent.click(screen.getByRole("tab", { name: /^Cost rates\s*1$/ }))
    expect(onSelectTab).toHaveBeenCalledWith("rates")
  })

  it("moves between tabs with arrow keys", async () => {
    const onSelectTab = vi.fn()
    render(<ReferencePage tab="aliases" onSelectTab={onSelectTab} />)

    screen.getByRole("tab", { name: "Aliases" }).focus()
    await userEvent.keyboard("{ArrowRight}")
    expect(onSelectTab).toHaveBeenCalledWith("rates")
  })
})

describe("Key alias panel", () => {
  it("labels scopes, offers Add alias for unnamed keys and starts the inline editor", async () => {
    const workbench = aliasWorkbench()
    vi.mocked(useKeyAliasWorkbench).mockReturnValue(workbench)
    render(<ReferencePage tab="aliases" onSelectTab={vi.fn()} />)

    expect(screen.getByRole("button", { name: /^Client keys\s*2$/ })).toHaveAttribute("aria-pressed", "true")
    expect(screen.getByText(/API keys your apps and tools send to CPA/)).toBeInTheDocument()
    expect(screen.getByText("Unnamed only (1)")).toBeInTheDocument()

    await userEvent.click(screen.getByRole("button", { name: "Add alias for sk-b…eta" }))
    expect(workbench.startEdit).toHaveBeenCalledWith(unnamed)
    await userEvent.click(screen.getByRole("button", { name: /^Upstream accounts\s*0$/ }))
    expect(workbench.selectScope).toHaveBeenCalledWith("account")
    await userEvent.click(screen.getByRole("checkbox", { name: "Unnamed only (1)" }))
    expect(workbench.setFilter).toHaveBeenCalledWith("unnamed")
  })

  it("commits the inline editor on Enter and cancels on Escape", async () => {
    const workbench = aliasWorkbench({ editingId: "sk-alpha" })
    vi.mocked(useKeyAliasWorkbench).mockReturnValue(workbench)
    render(<ReferencePage tab="aliases" onSelectTab={vi.fn()} />)

    const input = screen.getByRole("textbox", { name: "Alias for Cursor" })
    expect(input).toHaveValue("Cursor")
    await userEvent.clear(input)
    expect(screen.getByRole("button", { name: "Remove alias" })).toBeInTheDocument()
    await userEvent.type(input, "Cursor laptop{Enter}")
    expect(workbench.commitEdit).toHaveBeenCalledWith(named, "Cursor laptop")

    await userEvent.keyboard("{Escape}")
    expect(workbench.cancelEdit).toHaveBeenCalled()
  })

  it("flags aliases shared with other keys", () => {
    vi.mocked(useKeyAliasWorkbench).mockReturnValue(aliasWorkbench({ aliasUses: new Map([["cursor", 3]]) }))
    render(<ReferencePage tab="aliases" onSelectTab={vi.fn()} />)

    expect(screen.getByText("Also used by 2 other keys")).toBeInTheDocument()
  })

  it("shows a scoped load failure with its own retry", async () => {
    const retry = vi.fn()
    vi.mocked(useKeyAliasWorkbench).mockReturnValue(aliasWorkbench({ read: { status: "error", retry }, rows: [] }))
    render(<ReferencePage tab="aliases" onSelectTab={vi.fn()} />)

    expect(screen.getByText("Couldn't load client keys")).toBeInTheDocument()
    await userEvent.click(screen.getByRole("button", { name: "Retry" }))
    expect(retry).toHaveBeenCalledOnce()
  })

  it("tells empty data apart from an all-named filter result", () => {
    vi.mocked(useKeyAliasWorkbench).mockReturnValue(aliasWorkbench({ filter: "unnamed", rows: [] }))
    render(<ReferencePage tab="aliases" onSelectTab={vi.fn()} />)
    expect(screen.getByText("Every client key has an alias")).toBeInTheDocument()
    cleanup()

    vi.mocked(useKeyAliasWorkbench).mockReturnValue(aliasWorkbench({ read: { status: "empty", retry: vi.fn() }, rows: [] }))
    render(<ReferencePage tab="aliases" onSelectTab={vi.fn()} />)
    expect(screen.getByText("No client keys have been seen in usage yet")).toBeInTheDocument()
  })
})

describe("Cost rate panel", () => {
  it("lists rates read-only with missing models flagged and opens the editor", async () => {
    const workbench = rateWorkbench()
    vi.mocked(useCostRateWorkbench).mockReturnValue(workbench)
    render(<ReferencePage tab="rates" onSelectTab={vi.fn()} />)

    expect(screen.queryByRole("spinbutton")).not.toBeInTheDocument()
    expect(screen.getByText("Missing")).toBeInTheDocument()
    expect(screen.getByText("Priority")).toBeInTheDocument()
    await userEvent.click(screen.getByRole("button", { name: "Set rates for new-model" }))
    expect(workbench.openEditor).toHaveBeenCalledWith("new-model")
    await userEvent.click(screen.getByRole("button", { name: "Edit for gpt-5" }))
    expect(workbench.openEditor).toHaveBeenCalledWith("gpt-5")
  })

  it("edits one model in the side panel and saves only after a change", async () => {
    const workbench = rateWorkbench({ editingModel: "gpt-5" })
    vi.mocked(useCostRateWorkbench).mockReturnValue(workbench)
    render(<ReferencePage tab="rates" onSelectTab={vi.fn()} />)

    const sheet = screen.getByRole("dialog")
    const save = within(sheet).getByRole("button", { name: "Save rates" })
    expect(save).toBeDisabled()
    // Stored tier rates open the tier section.
    expect(within(sheet).getByRole("spinbutton", { name: "Priority prompt" })).toHaveValue(2.5)

    const prompt = within(sheet).getByRole("spinbutton", { name: "Prompt" })
    await userEvent.clear(prompt)
    await userEvent.type(prompt, "2")
    expect(within(sheet).getByText("Unsaved changes")).toBeInTheDocument()
    await userEvent.click(save)

    expect(workbench.saveRate).toHaveBeenCalledWith("gpt-5", expect.objectContaining({ prompt: "2", completion: "10", priorityPrompt: "2.5" }))
    expect(workbench.closeEditor).toHaveBeenCalledWith("gpt-5")
  })

  it("locks the rate inputs while a save is in flight", () => {
    vi.mocked(useCostRateWorkbench).mockReturnValue(rateWorkbench({ editingModel: "gpt-5", saving: true }))
    render(<ReferencePage tab="rates" onSelectTab={vi.fn()} />)

    const sheet = screen.getByRole("dialog")
    expect(within(sheet).getByRole("spinbutton", { name: "Prompt" })).toBeDisabled()
    expect(within(sheet).getByRole("button", { name: "Saving…" })).toBeDisabled()
  })

  it("ignores Escape while the draft has unsaved changes", async () => {
    const workbench = rateWorkbench({ editingModel: "gpt-5" })
    vi.mocked(useCostRateWorkbench).mockReturnValue(workbench)
    render(<ReferencePage tab="rates" onSelectTab={vi.fn()} />)

    const sheet = screen.getByRole("dialog")
    await userEvent.type(within(sheet).getByRole("spinbutton", { name: "Completion" }), "5")
    await userEvent.keyboard("{Escape}")
    expect(workbench.closeEditor).not.toHaveBeenCalled()
    expect(within(sheet).getByRole("button", { name: "Discard changes and close" })).toBeInTheDocument()
    await userEvent.click(within(sheet).getByRole("button", { name: "Discard" }))
    expect(workbench.closeEditor).toHaveBeenCalledWith()
  })

  it("closes an open rate editor when the page shows the alias tab", () => {
    const workbench = rateWorkbench({ editingModel: "gpt-5" })
    vi.mocked(useCostRateWorkbench).mockReturnValue(workbench)
    render(<ReferencePage tab="aliases" onSelectTab={vi.fn()} />)

    expect(workbench.closeEditor).toHaveBeenCalledWith()
  })

  it("keeps the editor open when saving fails", async () => {
    const workbench = rateWorkbench({ editingModel: "new-model", saveRate: vi.fn(async () => false) })
    vi.mocked(useCostRateWorkbench).mockReturnValue(workbench)
    render(<ReferencePage tab="rates" onSelectTab={vi.fn()} />)

    const sheet = screen.getByRole("dialog")
    expect(within(sheet).queryByRole("spinbutton", { name: "Priority prompt" })).not.toBeInTheDocument()
    await userEvent.type(within(sheet).getByRole("spinbutton", { name: "Prompt" }), "1")
    await userEvent.click(within(sheet).getByRole("button", { name: "Save rates" }))
    expect(workbench.saveRate).toHaveBeenCalled()
    expect(workbench.closeEditor).not.toHaveBeenCalled()
  })

  it("opens catalog sync in its own panel", async () => {
    render(<ReferencePage tab="rates" onSelectTab={vi.fn()} />)

    expect(screen.queryByTestId("price-sync-panel")).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole("button", { name: "Sync from catalog" }))
    expect(within(screen.getByRole("dialog")).getByTestId("price-sync-panel")).toBeInTheDocument()
  })

  it("shows a Cost Rates failure with its own retry and no sync button", async () => {
    const retry = vi.fn()
    vi.mocked(useCostRateWorkbench).mockReturnValue(rateWorkbench({ read: { status: "error", retry }, models: [], allModels: [], missingCount: undefined }))
    render(<ReferencePage tab="rates" onSelectTab={vi.fn()} />)

    expect(screen.getByText("Couldn't load cost rates")).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Sync from catalog" })).toBeDisabled()
    await userEvent.click(screen.getByRole("button", { name: "Retry" }))
    expect(retry).toHaveBeenCalledOnce()
  })
})
