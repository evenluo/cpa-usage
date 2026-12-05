import { cleanup, render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { useReferenceDataWorkbench, type UseReferenceDataWorkbenchResult } from "@/features/reference-data/use-reference-data-workbench"
import type { PricingEntry } from "@/types/api"
import { ReferencePage } from "./reference.lazy"

const emptyTierDrafts = { priorityPrompt: "", priorityCompletion: "", priorityCache: "", priorityCacheWrite: "", flexPrompt: "", flexCompletion: "", flexCache: "", flexCacheWrite: "" }

vi.mock("@tanstack/react-router", () => ({
  createLazyFileRoute: () => (config: unknown) => config,
}))
vi.mock("@/components/reference/price-sync-panel", () => ({
  PriceSyncPanel: () => <div data-testid="price-sync-panel" />,
}))
vi.mock("@/features/reference-data/use-reference-data-workbench", () => ({
  useReferenceDataWorkbench: vi.fn(),
}))

const retryAPIKeys = vi.fn()
const retryAccounts = vi.fn()
const retryPricing = vi.fn()

function workbenchResult(overrides: Partial<UseReferenceDataWorkbenchResult> = {}): UseReferenceDataWorkbenchResult {
  return {
    query: "",
    setQuery: vi.fn(),
    keyAliasScope: "api-key",
    selectKeyAliasScope: vi.fn(),
    scopeDescription: "Labels for API keys",
    apiKeyCount: undefined,
    accountCount: 1,
    aliasedAPIKeys: undefined,
    aliasedAccounts: 1,
    missingRates: 0,
    apiKeysRead: { status: "error", retry: retryAPIKeys },
    accountsRead: { status: "ready", retry: retryAccounts },
    pricingRead: { status: "ready", retry: retryPricing },
    aliasRead: { status: "error", retry: retryAPIKeys },
    filteredKeys: [],
    editingId: null,
    draftAlias: "",
    setDraftAlias: vi.fn(),
    startEdit: vi.fn(),
    cancelEdit: vi.fn(),
    saveEdit: vi.fn(),
    clearEdit: vi.fn(),
    models: ["gpt-5"],
    pricingMap: new Map(),
    getDraft: vi.fn(() => ({ prompt: "", completion: "", cache: "", cacheWrite: "", cacheWrite1h: "", ...emptyTierDrafts })),
    updateDraft: vi.fn(),
    saveRate: vi.fn(),
    discardDrafts: vi.fn(),
    savingModel: null,
    ...overrides,
  }
}

const apiKeyRow = {
  id: "sk-alpha",
  alias: "Agent API Key",
  displayName: "Agent API Key",
  name: "",
  identity: "sk-a…pha",
  provider: "OpenAI",
  type: "api-key",
  auth_type_name: "apikey",
  total_tokens: 17,
  canonical_valid_attempts: 1,
  total_cost: 1.5,
  cost_available: true,
  last_used_at: null,
}

beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(useReferenceDataWorkbench).mockReturnValue(workbenchResult())
})

afterEach(cleanup)

describe("ReferencePage read states", () => {
  it("keeps sibling panels truthful and retries only the failed API-key read", async () => {
    const user = userEvent.setup()
    render(<ReferencePage />)

    expect(screen.getByText("Couldn't load API keys")).toBeInTheDocument()
    expect(screen.getByText("gpt-5")).toBeInTheDocument()
    expect(screen.getByText("1 aliased")).toBeInTheDocument()
    expect(screen.getByText("Unavailable")).toBeInTheDocument()
    await user.click(screen.getAllByRole("button", { name: "Retry" })[0])
    expect(retryAPIKeys).toHaveBeenCalledTimes(1)
    expect(retryAccounts).not.toHaveBeenCalled()
    expect(retryPricing).not.toHaveBeenCalled()
  })

  it("renders an Accounts failure without masking API Keys or Cost Rates and retries only Accounts", async () => {
    const user = userEvent.setup()
    vi.mocked(useReferenceDataWorkbench).mockReturnValue(workbenchResult({
      keyAliasScope: "account",
      scopeDescription: "Labels for accounts",
      apiKeyCount: 1,
      aliasedAPIKeys: 1,
      apiKeysRead: { status: "ready", retry: retryAPIKeys },
      accountCount: undefined,
      aliasedAccounts: undefined,
      accountsRead: { status: "error", retry: retryAccounts },
      aliasRead: { status: "error", retry: retryAccounts },
    }))

    render(<ReferencePage />)

    expect(screen.getByText("Couldn't load accounts")).toBeInTheDocument()
    expect(screen.queryByText("No keys")).not.toBeInTheDocument()
    expect(screen.getByText("gpt-5")).toBeInTheDocument()
    expect(screen.getByText("1 aliased")).toBeInTheDocument()
    await user.click(screen.getAllByRole("button", { name: "Retry" })[0])
    expect(retryAccounts).toHaveBeenCalledTimes(1)
    expect(retryAPIKeys).not.toHaveBeenCalled()
    expect(retryPricing).not.toHaveBeenCalled()
  })

  it("renders real empty Accounts while preserving API Keys and Cost Rates", () => {
    vi.mocked(useReferenceDataWorkbench).mockReturnValue(workbenchResult({
      keyAliasScope: "account",
      scopeDescription: "Labels for accounts",
      apiKeyCount: 1,
      aliasedAPIKeys: 1,
      apiKeysRead: { status: "ready", retry: retryAPIKeys },
      accountCount: 0,
      aliasedAccounts: 0,
      accountsRead: { status: "empty", retry: retryAccounts },
      aliasRead: { status: "empty", retry: retryAccounts },
    }))

    render(<ReferencePage />)

    expect(screen.getByText("No keys")).toBeInTheDocument()
    expect(screen.queryByText("Couldn't load accounts")).not.toBeInTheDocument()
    expect(screen.getByText("gpt-5")).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Retry" })).not.toBeInTheDocument()
  })

  it("renders a Cost Rates failure without masking key data and retries only Cost Rates", async () => {
    const user = userEvent.setup()
    vi.mocked(useReferenceDataWorkbench).mockReturnValue(workbenchResult({
      apiKeyCount: 1,
      accountCount: 1,
      aliasedAPIKeys: 1,
      aliasedAccounts: 1,
      apiKeysRead: { status: "ready", retry: retryAPIKeys },
      accountsRead: { status: "ready", retry: retryAccounts },
      pricingRead: { status: "error", retry: retryPricing },
      aliasRead: { status: "ready", retry: retryAPIKeys },
      missingRates: undefined,
      filteredKeys: [apiKeyRow],
      models: [],
    }))

    render(<ReferencePage />)

    expect(screen.getByText("Couldn't load cost rates")).toBeInTheDocument()
    expect(screen.queryByText("No models")).not.toBeInTheDocument()
    expect(screen.getByText("Agent API Key")).toBeInTheDocument()
    await user.click(screen.getAllByRole("button", { name: "Retry" })[0])
    expect(retryPricing).toHaveBeenCalledTimes(1)
    expect(retryAPIKeys).not.toHaveBeenCalled()
    expect(retryAccounts).not.toHaveBeenCalled()
  })

  it("renders real empty Cost Rates while preserving key data", () => {
    vi.mocked(useReferenceDataWorkbench).mockReturnValue(workbenchResult({
      apiKeyCount: 1,
      accountCount: 1,
      aliasedAPIKeys: 1,
      aliasedAccounts: 1,
      apiKeysRead: { status: "ready", retry: retryAPIKeys },
      accountsRead: { status: "ready", retry: retryAccounts },
      pricingRead: { status: "empty", retry: retryPricing },
      aliasRead: { status: "ready", retry: retryAPIKeys },
      missingRates: 0,
      filteredKeys: [apiKeyRow],
      models: [],
    }))

    render(<ReferencePage />)

    expect(screen.getByText("No models")).toBeInTheDocument()
    expect(screen.queryByText("Couldn't load cost rates")).not.toBeInTheDocument()
    expect(screen.getByText("Agent API Key")).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Retry" })).not.toBeInTheDocument()
  })
})

describe("ReferencePage service tier rates", () => {
  it("reveals tier inputs on demand and routes edits to the tier draft field", async () => {
    const user = userEvent.setup()
    const updateDraft = vi.fn()
    vi.mocked(useReferenceDataWorkbench).mockReturnValue(workbenchResult({ updateDraft }))
    render(<ReferencePage />)

    expect(screen.queryByLabelText("Priority prompt")).not.toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Service tier rates" }))
    await user.type(screen.getByLabelText("Flex completion"), "5")
    expect(updateDraft).toHaveBeenCalledWith("gpt-5", "flexCompletion", "5")
  })

  it("opens tier inputs when a tier rate is stored and keeps them open while the draft is cleared", () => {
    const stored: PricingEntry = {
      model: "gpt-5", prompt_price_per_1m: 1, completion_price_per_1m: 2, cache_price_per_1m: 0.1,
      cache_write_price_per_1m: null, cache_write_1h_price_per_1m: null,
      priority: { prompt_price_per_1m: 2, completion_price_per_1m: null, cache_price_per_1m: null, cache_write_price_per_1m: null },
      flex: null,
    }
    vi.mocked(useReferenceDataWorkbench).mockReturnValue(workbenchResult({
      pricingMap: new Map([["gpt-5", stored]]),
      getDraft: vi.fn(() => ({ prompt: "1", completion: "2", cache: "0.1", cacheWrite: "", cacheWrite1h: "", ...emptyTierDrafts })),
    }))
    render(<ReferencePage />)
    expect(screen.getByLabelText("Priority prompt")).toHaveValue(null)
  })
})
