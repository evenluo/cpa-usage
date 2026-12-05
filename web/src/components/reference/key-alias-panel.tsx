import { useState, type KeyboardEvent, type ReactNode } from "react"
import { Pencil } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { aliasUseKey, KEY_ALIAS_SCOPES, type KeyAliasScope, type ReferenceKeyRow } from "@/features/reference-data/model"
import type { UseKeyAliasWorkbenchResult } from "@/features/reference-data/use-key-alias-workbench"
import { formatCompact, formatCost, formatRelativeAge } from "@/lib/format"
import { cn } from "@/lib/utils"
import { ReadFailure, RefreshFailure, SearchInput } from "./panel-parts"

const AUTH_TYPE_LABELS: Record<string, string> = { oauth: "OAuth", apikey: "API key" }

const ROW_GRID = "md:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_96px_96px_88px]"

export function KeyAliasPanel({ workbench }: { workbench: UseKeyAliasWorkbenchResult }) {
  const { scope, selectScope, summaries, read, rows, filter, setFilter } = workbench
  const scopeInfo = KEY_ALIAS_SCOPES.find((item) => item.value === scope)
  const unnamed = summaries[scope].unnamed
  const scopeNoun = scope === "api-key" ? "client keys" : "upstream accounts"

  return (
    <section aria-label="Key aliases" className="space-y-4">
      <div className="flex flex-col gap-3 md:flex-row md:items-end md:justify-between">
        <div className="space-y-2">
          <div role="group" aria-label="Alias scope" className="flex flex-wrap gap-2">
            {KEY_ALIAS_SCOPES.map((item) => (
              <ScopeButton
                key={item.value}
                label={item.label}
                total={summaries[item.value].total}
                checked={scope === item.value}
                onSelect={() => selectScope(item.value)}
              />
            ))}
          </div>
          <p className="text-sm text-muted-foreground">{scopeInfo?.description}</p>
        </div>
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <label className="flex items-center gap-2 text-sm text-muted-foreground">
            <input
              type="checkbox"
              checked={filter === "unnamed"}
              onChange={(event) => setFilter(event.target.checked ? "unnamed" : "all")}
              className="accent-terracotta-500"
            />
            Unnamed only{unnamed !== undefined ? ` (${unnamed})` : ""}
          </label>
          <SearchInput name="key-alias-search" value={workbench.query} onChange={workbench.setQuery} placeholder="Search alias or key" />
        </div>
      </div>

      {read.refreshError ? <RefreshFailure onRetry={read.retry} /> : null}

      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <div className={cn("hidden gap-4 border-b border-border px-4 py-2 text-[11px] font-medium uppercase tracking-wide text-muted-foreground md:grid", ROW_GRID)}>
          <span>Alias</span>
          <span>{scope === "api-key" ? "Key" : "Account"}</span>
          <span>Last used</span>
          <span className="text-right">Tokens</span>
          <span className="text-right">Cost</span>
        </div>
        {read.status === "loading" ? (
          <div className="space-y-2 p-4">
            <Skeleton className="h-10 w-full" />
            <Skeleton className="h-10 w-full" />
            <Skeleton className="h-10 w-full" />
          </div>
        ) : read.status === "error" ? (
          <ReadFailure message={`Couldn't load ${scopeNoun}`} onRetry={read.retry} />
        ) : rows.length === 0 ? (
          <p className="p-8 text-center text-sm text-muted-foreground">
            {read.status === "empty" ? `No ${scopeNoun} have been seen in usage yet` : filter === "unnamed" && !workbench.query ? `Every ${scopeNoun.replace(/s$/, "")} has an alias` : "No matches"}
          </p>
        ) : (
          <ul className="divide-y divide-border">
            {rows.map((row) => (
              <KeyAliasRow key={row.id} row={row} scope={scope} workbench={workbench} />
            ))}
          </ul>
        )}
      </div>
    </section>
  )
}

function ScopeButton({ label, total, checked, onSelect }: { label: string; total?: number; checked: boolean; onSelect: () => void }) {
  return (
    <button
      type="button"
      aria-pressed={checked}
      onClick={onSelect}
      className={cn(
        "rounded-full border px-3 py-1 text-sm transition-colors",
        checked ? "border-foreground/70 bg-foreground text-background" : "border-border text-muted-foreground hover:text-foreground",
      )}
    >
      {label}
      {total !== undefined ? <span className={cn("ml-1.5 tabular-nums", checked ? "text-background/70" : "text-muted-foreground")}>{total}</span> : null}
    </button>
  )
}

function KeyAliasRow({ row, scope, workbench }: { row: ReferenceKeyRow; scope: KeyAliasScope; workbench: UseKeyAliasWorkbenchResult }) {
  const editing = workbench.editingId === row.id
  const pending = workbench.pendingId === row.id
  const sharedWith = row.alias ? (workbench.aliasUses.get(aliasUseKey(row.alias)) ?? 1) - 1 : 0
  const keyLabel = row.alias || row.identity

  return (
    <li className={cn("grid grid-cols-3 gap-x-4 gap-y-2 px-4 py-3 md:items-center", ROW_GRID, editing && "bg-muted/40")}>
      <div className="col-span-3 min-w-0 md:col-span-1">
        {editing ? (
          <AliasEditor row={row} pending={pending} workbench={workbench} />
        ) : (
          <button
            type="button"
            onClick={() => workbench.startEdit(row)}
            className="group flex max-w-full items-center gap-2 rounded-md text-left outline-hidden focus-visible:ring-1 focus-visible:ring-terracotta-500"
          >
            <span className="sr-only">{row.alias ? `Edit alias for ${keyLabel}` : `Add alias for ${keyLabel}`}</span>
            {row.alias ? (
              <span className="truncate text-sm font-medium" aria-hidden="true">{row.alias}</span>
            ) : (
              <span className="text-sm text-terracotta-600 dark:text-terracotta-400" aria-hidden="true">+ Add alias</span>
            )}
            {row.alias ? <Pencil className="h-3.5 w-3.5 shrink-0 text-muted-foreground opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100" aria-hidden="true" /> : null}
          </button>
        )}
        {sharedWith > 0 && !editing ? (
          <p className="mt-0.5 text-[11px] text-amber-700 dark:text-amber-300" title="Usage stays attributed to each key, so this name appears on several rows in dashboards.">
            Also used by {sharedWith} other {sharedWith === 1 ? "key" : "keys"}
          </p>
        ) : null}
      </div>

      <div className="col-span-3 min-w-0 md:col-span-1">
        <p className="truncate font-mono text-xs" title={row.identity}>{row.identity}</p>
        {row.name && row.name !== row.identity ? <p className="truncate text-[11px] text-muted-foreground" title={row.name}>{row.name}</p> : null}
        {scope === "account" ? (
          <div className="mt-1 flex flex-wrap gap-1">
            {row.provider ? <Badge variant="outline" className="px-1.5 py-0 text-[10px]">{row.provider}</Badge> : null}
            {row.type && row.type !== row.provider ? <Badge variant="outline" className="px-1.5 py-0 text-[10px]">{row.type}</Badge> : null}
            {row.auth_type_name ? <Badge variant="outline" className="px-1.5 py-0 text-[10px]">{AUTH_TYPE_LABELS[row.auth_type_name] ?? row.auth_type_name}</Badge> : null}
          </div>
        ) : null}
      </div>

      <MobileLabeled label="Last used">
        <span className="text-sm text-muted-foreground" title={row.last_used_at ?? undefined}>
          {row.last_used_at ? formatRelativeAge(row.last_used_at) : "Never"}
        </span>
      </MobileLabeled>
      <MobileLabeled label="Tokens" alignRight>
        <span className="text-sm tabular-nums">{row.canonical_valid_attempts > 0 ? formatCompact(row.total_tokens, 1) : "-"}</span>
      </MobileLabeled>
      <MobileLabeled label="Cost" alignRight>
        <span className="text-sm tabular-nums">{row.cost_available ? formatCost(row.total_cost) : "-"}</span>
      </MobileLabeled>
    </li>
  )
}

function MobileLabeled({ label, alignRight, children }: { label: string; alignRight?: boolean; children: ReactNode }) {
  return (
    <div className={cn("min-w-0", alignRight && "md:text-right")}>
      <span className="block text-[10px] uppercase tracking-wide text-muted-foreground md:hidden">{label}</span>
      {children}
    </div>
  )
}

function AliasEditor({ row, pending, workbench }: { row: ReferenceKeyRow; pending: boolean; workbench: UseKeyAliasWorkbenchResult }) {
  const [draft, setDraft] = useState(row.alias)
  const label = row.alias || row.identity
  const commit = () => void workbench.commitEdit(row, draft)
  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === "Enter") {
      event.preventDefault()
      commit()
    } else if (event.key === "Escape") {
      event.preventDefault()
      workbench.cancelEdit()
    }
  }
  const willClear = Boolean(row.alias) && draft.trim() === ""

  return (
    <div className="space-y-1.5">
      <input
        name={`key-alias-${row.id}`}
        aria-label={`Alias for ${label}`}
        value={draft}
        onChange={(event) => setDraft(event.target.value)}
        onKeyDown={onKeyDown}
        maxLength={80}
        autoFocus
        disabled={pending}
        placeholder="e.g. Cursor on laptop"
        className="h-8 w-full rounded-md border border-border bg-background px-2.5 text-sm font-medium outline-hidden focus-visible:ring-1 focus-visible:ring-terracotta-500"
      />
      <div className="flex flex-wrap items-center gap-1.5">
        <Button type="button" size="sm" className="h-7 px-2.5 text-xs" disabled={pending} onClick={commit}>
          {willClear ? "Remove alias" : "Save"}
        </Button>
        <Button type="button" size="sm" variant="ghost" className="h-7 px-2.5 text-xs" disabled={pending} onClick={workbench.cancelEdit}>
          Cancel
        </Button>
        {row.alias && !willClear ? (
          <Button type="button" size="sm" variant="ghost" className="h-7 px-2.5 text-xs text-red-600 hover:text-red-700" disabled={pending} onClick={() => void workbench.clearAlias(row)}>
            Remove
          </Button>
        ) : null}
        <span className="hidden text-[11px] text-muted-foreground lg:inline">Enter to save · Esc to cancel</span>
      </div>
    </div>
  )
}
