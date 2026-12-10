import { useCallback, useMemo, useState } from "react"
import { useToast } from "@/components/providers/toast-provider"
import { useAPIKeys, useDeleteAPIKeyAlias, useDeleteAlias, useKeys, useUpdateAPIKeyAlias, useUpdateAlias } from "@/hooks/useKeys"
import {
  buildKeyAliasClearCommand,
  buildKeyAliasSaveCommand,
  countAliasedRows,
  countAliasUses,
  filterKeyAliasRows,
  normalizeAccountKeyRows,
  normalizeAPIKeyRows,
  resolveKeyAliasEdit,
  type KeyAliasFilter,
  type KeyAliasScope,
  type ReferenceKeyRow,
} from "./model"
import { buildReferenceReadState, type ReferenceReadState } from "./read-state"

export interface KeyAliasScopeSummary {
  total?: number
  unnamed?: number
}

export interface UseKeyAliasWorkbenchResult {
  scope: KeyAliasScope
  selectScope: (scope: KeyAliasScope) => void
  query: string
  setQuery: (query: string) => void
  filter: KeyAliasFilter
  setFilter: (filter: KeyAliasFilter) => void
  summaries: Record<KeyAliasScope, KeyAliasScopeSummary>
  /** Unnamed rows across both scopes, once both have loaded. */
  unnamedTotal?: number
  read: ReferenceReadState
  rows: ReferenceKeyRow[]
  /** Alias use counts within the active scope, keyed by aliasUseKey. */
  aliasUses: Map<string, number>
  editingId: string | null
  startEdit: (row: ReferenceKeyRow) => void
  cancelEdit: () => void
  /** Saves, clears or just closes the editor depending on the draft. Resolves true once the editor can close. */
  commitEdit: (row: ReferenceKeyRow, draft: string) => Promise<boolean>
  clearAlias: (row: ReferenceKeyRow) => Promise<boolean>
  pendingId: string | null
}

/**
 * Owns Key Alias state for both alias scopes: the active scope, search and
 * filter, the single inline editor, and save/clear wiring.
 */
export function useKeyAliasWorkbench(): UseKeyAliasWorkbenchResult {
  const accountsQuery = useKeys()
  const apiKeysQuery = useAPIKeys()
  const updateAlias = useUpdateAlias()
  const updateAPIKeyAlias = useUpdateAPIKeyAlias()
  const deleteAlias = useDeleteAlias()
  const deleteAPIKeyAlias = useDeleteAPIKeyAlias()
  const toast = useToast()
  const [scope, setScope] = useState<KeyAliasScope>("api-key")
  const [query, setQuery] = useState("")
  const [filter, setFilter] = useState<KeyAliasFilter>("all")
  const [editingId, setEditingId] = useState<string | null>(null)
  const [pendingId, setPendingId] = useState<string | null>(null)
  const cancelEdit = useCallback(() => setEditingId(null), [])

  const apiKeyRows = useMemo(() => normalizeAPIKeyRows(apiKeysQuery.data ?? []), [apiKeysQuery.data])
  const accountRows = useMemo(() => normalizeAccountKeyRows(accountsQuery.data ?? []), [accountsQuery.data])
  const scopeRows = scope === "api-key" ? apiKeyRows : accountRows
  const rows = useMemo(() => filterKeyAliasRows(scopeRows, query, filter), [scopeRows, query, filter])
  const aliasUses = useMemo(() => countAliasUses(scopeRows), [scopeRows])

  const apiKeysRead = buildReferenceReadState({
    data: apiKeysQuery.data,
    isLoading: apiKeysQuery.isLoading,
    error: apiKeysQuery.error,
    isEmpty: (data) => data.length === 0,
    retry: () => void apiKeysQuery.refetch(),
  })
  const accountsRead = buildReferenceReadState({
    data: accountsQuery.data,
    isLoading: accountsQuery.isLoading,
    error: accountsQuery.error,
    isEmpty: (data) => data.length === 0,
    retry: () => void accountsQuery.refetch(),
  })

  const summarize = (data: unknown[] | undefined, normalized: ReferenceKeyRow[]): KeyAliasScopeSummary =>
    data === undefined ? {} : { total: normalized.length, unnamed: normalized.length - countAliasedRows(normalized) }
  const summaries: Record<KeyAliasScope, KeyAliasScopeSummary> = {
    "api-key": summarize(apiKeysQuery.data, apiKeyRows),
    account: summarize(accountsQuery.data, accountRows),
  }
  const unnamedTotal =
    summaries["api-key"].unnamed === undefined || summaries.account.unnamed === undefined
      ? undefined
      : summaries["api-key"].unnamed + summaries.account.unnamed

  // An edit only lives while its row stays visible; any change of the visible set closes it.
  function updateQuery(next: string) {
    setQuery(next)
    setEditingId(null)
  }

  function updateFilter(next: KeyAliasFilter) {
    setFilter(next)
    setEditingId(null)
  }

  function selectScope(next: KeyAliasScope) {
    setScope(next)
    setEditingId(null)
  }

  async function runSave(row: ReferenceKeyRow, alias: string): Promise<boolean> {
    const command = buildKeyAliasSaveCommand(scope, row, alias)
    if (!command.valid) {
      toast.error("Failed to save alias")
      return false
    }
    setPendingId(row.id)
    try {
      if (command.scope === "api-key") await updateAPIKeyAlias.mutateAsync({ id: command.id, alias: command.alias })
      else await updateAlias.mutateAsync({ id: command.id, alias: command.alias })
      toast.success("Alias saved")
      return true
    } catch {
      toast.error("Failed to save alias")
      return false
    } finally {
      setPendingId(null)
    }
  }

  async function clearAlias(row: ReferenceKeyRow): Promise<boolean> {
    const command = buildKeyAliasClearCommand(scope, row)
    if (!command.valid) {
      toast.error("Failed to remove alias")
      return false
    }
    setPendingId(row.id)
    try {
      if (command.scope === "api-key") await deleteAPIKeyAlias.mutateAsync(command.id)
      else await deleteAlias.mutateAsync(command.id)
      setEditingId((current) => (current === row.id ? null : current))
      toast.success("Alias removed")
      return true
    } catch {
      toast.error("Failed to remove alias")
      return false
    } finally {
      setPendingId(null)
    }
  }

  async function commitEdit(row: ReferenceKeyRow, draft: string): Promise<boolean> {
    const intent = resolveKeyAliasEdit(row, draft)
    let done = true
    if (intent.kind === "save") done = await runSave(row, intent.alias)
    else if (intent.kind === "clear") done = await clearAlias(row)
    if (done) setEditingId((current) => (current === row.id ? null : current))
    return done
  }

  return {
    scope,
    selectScope,
    query,
    setQuery: updateQuery,
    filter,
    setFilter: updateFilter,
    summaries,
    unnamedTotal,
    read: scope === "api-key" ? apiKeysRead : accountsRead,
    rows,
    aliasUses,
    editingId,
    startEdit: (row) => setEditingId(row.id),
    cancelEdit,
    commitEdit,
    clearAlias,
    pendingId,
  }
}
