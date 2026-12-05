import { act, renderHook } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { useToast } from "@/components/providers/toast-provider"
import { useAPIKeys, useDeleteAPIKeyAlias, useDeleteAlias, useKeys, useUpdateAPIKeyAlias, useUpdateAlias } from "@/hooks/useKeys"
import type { APIKeyAliasTarget, KeyIdentity } from "@/types/api"
import { useKeyAliasWorkbench } from "./use-key-alias-workbench"

vi.mock("@/components/providers/toast-provider", () => ({ useToast: vi.fn() }))
vi.mock("@/hooks/useKeys", () => ({
  useKeys: vi.fn(),
  useAPIKeys: vi.fn(),
  useUpdateAlias: vi.fn(),
  useUpdateAPIKeyAlias: vi.fn(),
  useDeleteAlias: vi.fn(),
  useDeleteAPIKeyAlias: vi.fn(),
}))

const apiKey: APIKeyAliasTarget = {
  id: "sk-alpha",
  identity: "sk-alpha-trace",
  displayName: "Alpha Alias",
  alias: "Alpha Alias",
  provider: "OpenAI",
  auth_type: 2,
  auth_type_name: "apikey",
  total_requests: 3,
  success_count: 2,
  failure_count: 1,
  input_tokens: 10,
  output_tokens: 5,
  reasoning_tokens: 0,
  cache_read_tokens: 2,
  total_tokens: 17,
  canonical_valid_attempts: 1,
  total_cost: 1.5,
  cost_available: true,
  cost_status: "available",
  first_used_at: null,
  last_used_at: null,
}
const unnamedAPIKey: APIKeyAliasTarget = { ...apiKey, id: "sk-beta", identity: "sk-beta-trace", displayName: "sk-beta-trace", alias: "" }
const sharedAPIKey: APIKeyAliasTarget = { ...apiKey, id: "sk-gamma", identity: "sk-gamma-trace", alias: "alpha alias" }

const accountKey: KeyIdentity = {
  id: 7,
  name: "Account Name",
  displayName: "Account Display",
  alias: "",
  auth_type: 1,
  auth_type_name: "oauth",
  identity: "acct-trace",
  type: "claude",
  provider: "Anthropic",
  disabled: false,
  total_tokens: 25,
  canonical_valid_attempts: 1,
  total_cost: 2,
  cost_available: false,
  last_used_at: "2026-05-18T00:00:00Z",
}

const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }
const updateAPIKeyAlias = { mutateAsync: vi.fn() }
const updateAlias = { mutateAsync: vi.fn() }
const deleteAPIKeyAlias = { mutateAsync: vi.fn() }
const deleteAlias = { mutateAsync: vi.fn() }
const retryAPIKeys = vi.fn()
const retryAccounts = vi.fn()

function mockSources(overrides: { apiKeys?: object; accounts?: object } = {}) {
  vi.mocked(useToast).mockReturnValue(toast)
  vi.mocked(useAPIKeys).mockReturnValue({ data: [apiKey, unnamedAPIKey, sharedAPIKey], isLoading: false, error: null, refetch: retryAPIKeys, ...overrides.apiKeys } as never)
  vi.mocked(useKeys).mockReturnValue({ data: [accountKey], isLoading: false, error: null, refetch: retryAccounts, ...overrides.accounts } as never)
  vi.mocked(useUpdateAPIKeyAlias).mockReturnValue(updateAPIKeyAlias as never)
  vi.mocked(useUpdateAlias).mockReturnValue(updateAlias as never)
  vi.mocked(useDeleteAPIKeyAlias).mockReturnValue(deleteAPIKeyAlias as never)
  vi.mocked(useDeleteAlias).mockReturnValue(deleteAlias as never)
}

describe("useKeyAliasWorkbench", () => {
  beforeEach(() => mockSources())
  afterEach(() => vi.clearAllMocks())

  it("starts on client keys with per-scope totals, unnamed counts and shared alias counts", () => {
    const { result } = renderHook(() => useKeyAliasWorkbench())

    expect(result.current.scope).toBe("api-key")
    expect(result.current.rows.map((row) => row.id)).toEqual(["sk-alpha", "sk-beta", "sk-gamma"])
    expect(result.current.summaries).toEqual({ "api-key": { total: 3, unnamed: 1 }, account: { total: 1, unnamed: 1 } })
    expect(result.current.unnamedTotal).toBe(2)
    expect(result.current.aliasUses.get("alpha alias")).toBe(2)
  })

  it("keeps each scope's read state independent and retries only the failed one", () => {
    mockSources({ apiKeys: { data: undefined, error: new Error("boom") } })
    const { result } = renderHook(() => useKeyAliasWorkbench())

    expect(result.current.read.status).toBe("error")
    expect(result.current.summaries["api-key"]).toEqual({})
    expect(result.current.unnamedTotal).toBeUndefined()
    result.current.read.retry()
    expect(retryAPIKeys).toHaveBeenCalledOnce()

    act(() => result.current.selectScope("account"))
    expect(result.current.read.status).toBe("ready")
    expect(retryAccounts).not.toHaveBeenCalled()
  })

  it("filters to unnamed rows and closes the editor when switching scope", () => {
    const { result } = renderHook(() => useKeyAliasWorkbench())

    act(() => result.current.setFilter("unnamed"))
    expect(result.current.rows.map((row) => row.id)).toEqual(["sk-beta"])

    act(() => result.current.startEdit(result.current.rows[0]))
    expect(result.current.editingId).toBe("sk-beta")
    act(() => result.current.selectScope("account"))
    expect(result.current.editingId).toBeNull()
    expect(result.current.rows.map((row) => row.id)).toEqual(["7"])
  })

  it("closes the editor when search or filter changes the visible rows", () => {
    const { result } = renderHook(() => useKeyAliasWorkbench())

    act(() => result.current.startEdit(result.current.rows[0]))
    act(() => result.current.setQuery("beta"))
    expect(result.current.editingId).toBeNull()
    act(() => result.current.startEdit(result.current.rows[0]))
    act(() => result.current.setFilter("unnamed"))
    expect(result.current.editingId).toBeNull()
  })

  it("saves a trimmed alias for the active scope and closes the editor", async () => {
    updateAPIKeyAlias.mutateAsync.mockResolvedValue({ alias: "Beta" })
    updateAlias.mutateAsync.mockResolvedValue({ alias: "Ops" })
    const { result } = renderHook(() => useKeyAliasWorkbench())
    const beta = result.current.rows[1]

    act(() => result.current.startEdit(beta))
    await act(async () => {
      expect(await result.current.commitEdit(beta, "  Beta ")).toBe(true)
    })
    expect(updateAPIKeyAlias.mutateAsync).toHaveBeenCalledWith({ id: "sk-beta", alias: "Beta" })
    expect(result.current.editingId).toBeNull()

    act(() => result.current.selectScope("account"))
    await act(async () => {
      await result.current.commitEdit(result.current.rows[0], "Ops")
    })
    expect(updateAlias.mutateAsync).toHaveBeenCalledWith({ id: 7, alias: "Ops" })
  })

  it("treats an emptied alias as remove and an untouched one as no request", async () => {
    deleteAPIKeyAlias.mutateAsync.mockResolvedValue(undefined)
    const { result } = renderHook(() => useKeyAliasWorkbench())
    const alpha = result.current.rows[0]

    act(() => result.current.startEdit(alpha))
    await act(async () => {
      await result.current.commitEdit(alpha, "Alpha Alias")
    })
    expect(updateAPIKeyAlias.mutateAsync).not.toHaveBeenCalled()
    expect(deleteAPIKeyAlias.mutateAsync).not.toHaveBeenCalled()
    expect(result.current.editingId).toBeNull()

    act(() => result.current.startEdit(alpha))
    await act(async () => {
      await result.current.commitEdit(alpha, "   ")
    })
    expect(deleteAPIKeyAlias.mutateAsync).toHaveBeenCalledWith("sk-alpha")
    expect(toast.success).toHaveBeenCalledWith("Alias removed")
    expect(result.current.editingId).toBeNull()
  })

  it("keeps the editor open and reports a failed save or remove", async () => {
    updateAPIKeyAlias.mutateAsync.mockRejectedValue(new Error("nope"))
    deleteAPIKeyAlias.mutateAsync.mockRejectedValue(new Error("nope"))
    const { result } = renderHook(() => useKeyAliasWorkbench())
    const alpha = result.current.rows[0]

    act(() => result.current.startEdit(alpha))
    await act(async () => {
      expect(await result.current.commitEdit(alpha, "Other")).toBe(false)
    })
    expect(toast.error).toHaveBeenCalledWith("Failed to save alias")
    expect(result.current.editingId).toBe("sk-alpha")

    await act(async () => {
      expect(await result.current.clearAlias(alpha)).toBe(false)
    })
    expect(toast.error).toHaveBeenCalledWith("Failed to remove alias")
    expect(result.current.editingId).toBe("sk-alpha")
    expect(result.current.pendingId).toBeNull()
  })
})
