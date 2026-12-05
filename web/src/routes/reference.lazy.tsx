import { useState } from "react"
import { createLazyFileRoute } from "@tanstack/react-router"
import { Check, Pencil, Search, Trash2, X } from "lucide-react"
import { PriceSyncPanel } from "@/components/reference/price-sync-panel"
import { RateInput } from "@/components/reference/rate-input"
import { SummaryCard } from "@/components/reference/summary-card"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import {
  hasStoredServiceTierRates,
  KEY_ALIAS_SCOPES,
  SERVICE_TIER_RATE_FIELDS,
  SERVICE_TIERS,
  serviceTierDraftField,
} from "@/features/reference-data/model"
import { useReferenceDataWorkbench } from "@/features/reference-data/use-reference-data-workbench"
import { formatCompact, formatCost, formatDate } from "@/lib/format"
import { cn } from "@/lib/utils"

export const Route = createLazyFileRoute("/reference")({
  component: ReferencePage,
})

export function ReferencePage() {
  const {
    query,
    setQuery,
    keyAliasScope,
    selectKeyAliasScope,
    scopeDescription,
    apiKeyCount,
    accountCount,
    aliasedAPIKeys,
    aliasedAccounts,
    missingRates,
    apiKeysRead,
    accountsRead,
    pricingRead,
    aliasRead,
    filteredKeys,
    editingId,
    draftAlias,
    setDraftAlias,
    startEdit,
    cancelEdit,
    saveEdit,
    clearEdit,
    models,
    pricingMap,
    getDraft,
    updateDraft,
    discardDrafts,
    saveRate,
    savingModel,
  } = useReferenceDataWorkbench()
  const [tierRatesOpen, setTierRatesOpen] = useState<Record<string, boolean>>({})

  return (
    <div className="animate-slide-up mx-auto max-w-7xl space-y-6">
      <header>
        <h1 className="font-serif text-3xl font-semibold tracking-tight">
          Reference
        </h1>
      </header>

      <div className="grid gap-3 md:grid-cols-3">
        <SummaryCard label="API Keys" value={apiKeyCount} caption={aliasedAPIKeys === undefined ? undefined : `${aliasedAPIKeys} aliased`} loading={apiKeysRead.status === "loading"} error={apiKeysRead.status === "error"} refreshError={Boolean(apiKeysRead.refreshError)} onRetry={apiKeysRead.retry} />
        <SummaryCard label="Accounts" value={accountCount} caption={aliasedAccounts === undefined ? undefined : `${aliasedAccounts} aliased`} loading={accountsRead.status === "loading"} error={accountsRead.status === "error"} refreshError={Boolean(accountsRead.refreshError)} onRetry={accountsRead.retry} />
        <SummaryCard label="Missing Cost Rates" value={missingRates} loading={pricingRead.status === "loading"} error={pricingRead.status === "error"} refreshError={Boolean(pricingRead.refreshError)} onRetry={pricingRead.retry} tone={(missingRates ?? 0) > 0 ? "amber" : "green"} />
      </div>

      <Card>
        <CardHeader className="flex flex-col items-start justify-between gap-4 md:flex-row md:flex-wrap">
          <div>
            <CardTitle>Key Aliases</CardTitle>
            <CardDescription>{scopeDescription}</CardDescription>
          </div>
          <div className="flex w-full flex-col gap-2 md:w-auto md:flex-row md:flex-wrap md:items-center md:justify-end">
            <div className="flex max-w-full items-center overflow-x-auto rounded-lg border border-border bg-card p-1">
              {KEY_ALIAS_SCOPES.map((item) => (
                <button
                  key={item.value}
                  onClick={() => {
                    selectKeyAliasScope(item.value)
                  }}
                  aria-label={`Key alias scope: ${item.label}`}
                  aria-pressed={keyAliasScope === item.value}
                  className={cn(
                    "shrink-0 rounded-md px-2.5 py-1 text-xs font-medium transition-colors",
                    keyAliasScope === item.value
                      ? "bg-terracotta-500 text-white"
                      : "text-muted-foreground hover:bg-muted hover:text-foreground"
                  )}
                >
                  {item.label}
                </button>
              ))}
            </div>
            <div className="flex w-full items-center gap-2 rounded-lg border border-border bg-background px-3 py-2 md:w-auto">
              <Search className="h-4 w-4 text-muted-foreground" />
              <input
                name="key-alias-search"
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                placeholder="Search"
                className="min-w-0 flex-1 bg-transparent text-sm outline-hidden placeholder:text-muted-foreground md:min-w-[200px]"
              />
            </div>
          </div>
        </CardHeader>
        <CardContent>
          {aliasRead.refreshError ? (
            <div className="mb-3 flex items-center justify-between gap-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900 dark:border-amber-900 dark:bg-amber-950/30 dark:text-amber-200">
              <span>Refresh failed. Showing last result.</span>
              <Button type="button" size="sm" variant="outline" onClick={aliasRead.retry}>Retry</Button>
            </div>
          ) : null}
          <div className="space-y-2">
            {aliasRead.status === "loading" ? (
              <>
                <Skeleton className="h-16 w-full" />
                <Skeleton className="h-16 w-full" />
                <Skeleton className="h-16 w-full" />
              </>
            ) : aliasRead.status === "error" ? (
              <div className="flex flex-col items-center justify-center gap-3 rounded-lg border border-dashed border-border p-6 text-center text-sm text-red-600">
                <span>Couldn't load {keyAliasScope === "api-key" ? "API keys" : "accounts"}</span>
                <Button type="button" size="sm" variant="outline" onClick={aliasRead.retry}>Retry</Button>
              </div>
            ) : filteredKeys.length === 0 ? (
              <div className="rounded-lg border border-dashed border-border p-6 text-center text-sm text-muted-foreground">
                No keys
              </div>
            ) : (
              filteredKeys.map((key) => {
                const editing = editingId === key.id
                const label = key.alias || key.displayName || key.name || key.identity
                return (
                  <div
                    key={key.id}
                    className="grid items-center gap-3 rounded-lg border border-border p-3 md:grid-cols-[1fr_120px_130px_100px]"
                  >
                    <div className="min-w-0">
                      {editing ? (
                        <input
                          name={`key-alias-${key.id}`}
                          value={draftAlias}
                          onChange={(event) => setDraftAlias(event.target.value)}
                          className="h-9 w-full rounded-md border border-border bg-background px-3 text-sm font-medium outline-hidden focus-visible:ring-1 focus-visible:ring-terracotta-500"
                          maxLength={80}
                          autoFocus
                        />
                      ) : (
                        <p className="truncate text-sm font-medium">{label}</p>
                      )}
                      <p className="mt-0.5 truncate text-xs text-muted-foreground">{key.identity}</p>
                      <div className="mt-1.5 flex flex-wrap gap-1">
                        <Badge variant="outline" className="text-[10px]">{key.provider}</Badge>
                        <Badge variant="outline" className="text-[10px]">{key.type}</Badge>
                        <Badge variant="outline" className="text-[10px]">{key.auth_type_name}</Badge>
                      </div>
                    </div>

                    <div>
                      <p className="text-[10px] font-medium uppercase text-muted-foreground">Last used</p>
                      <p className="mt-0.5 text-sm font-medium">{formatDate(key.last_used_at)}</p>
                    </div>

                    <div>
                      <p className="text-[10px] font-medium uppercase text-muted-foreground">Usage</p>
                      <p className="mt-0.5 text-sm font-medium">
                        {key.canonical_valid_attempts > 0 ? `${formatCompact(key.total_tokens, 2)} tokens` : "Tokens unavailable"}
                      </p>
                      <p className="text-xs text-muted-foreground">
                        {key.cost_available ? formatCost(key.total_cost) : "Cost unavailable"}
                      </p>
                    </div>

                    <div className="flex justify-end gap-1">
                      {editing ? (
                        <>
                          <Button variant="ghost" size="icon" className="h-8 w-8" onClick={() => void saveEdit(key)}>
                            <span className="sr-only">Save alias for {label}</span>
                            <Check className="h-4 w-4" />
                          </Button>
                          <Button variant="ghost" size="icon" className="h-8 w-8" onClick={() => cancelEdit()}>
                            <span className="sr-only">Cancel alias edit for {label}</span>
                            <X className="h-4 w-4" />
                          </Button>
                        </>
                      ) : (
                        <>
                          <Button variant="ghost" size="icon" className="h-8 w-8" onClick={() => startEdit(key)}>
                            <span className="sr-only">Edit alias for {label}</span>
                            <Pencil className="h-4 w-4" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8"
                            disabled={!key.alias}
                            onClick={() => void clearEdit(key)}
                          >
                            <span className="sr-only">Clear alias for {label}</span>
                            <Trash2 className="h-4 w-4" />
                          </Button>
                        </>
                      )}
                    </div>
                  </div>
                )
              })
            )}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Cost Rates</CardTitle>
          <CardDescription>Per 1M tokens, used for Cost</CardDescription>
        </CardHeader>
        <CardContent>
          {pricingRead.status === "ready" || pricingRead.status === "empty" ? <PriceSyncPanel onApplied={discardDrafts} /> : null}
          {pricingRead.refreshError ? (
            <div className="mb-3 flex items-center justify-between gap-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900 dark:border-amber-900 dark:bg-amber-950/30 dark:text-amber-200">
              <span>Refresh failed. Showing last result.</span>
              <Button type="button" size="sm" variant="outline" onClick={pricingRead.retry}>Retry</Button>
            </div>
          ) : null}
          <div className="space-y-2">
            {pricingRead.status === "loading" ? (
              <>
                <Skeleton className="h-16 w-full" />
                <Skeleton className="h-16 w-full" />
              </>
            ) : pricingRead.status === "error" ? (
              <div className="flex flex-col items-center justify-center gap-3 rounded-lg border border-dashed border-border p-6 text-center text-sm text-red-600">
                <span>Couldn't load cost rates</span>
                <Button type="button" size="sm" variant="outline" onClick={pricingRead.retry}>Retry</Button>
              </div>
            ) : models.length === 0 ? (
              <div className="rounded-lg border border-dashed border-border p-6 text-center text-sm text-muted-foreground">
                No models
              </div>
            ) : (
              models.map((model) => {
                const draft = getDraft(model)
                const configured = pricingMap.has(model)
                const showTierRates = tierRatesOpen[model] ?? hasStoredServiceTierRates(pricingMap.get(model))
                return (
                  <div key={model} className="space-y-3 rounded-lg border border-border p-3">
                    <div className="grid items-end gap-3 md:grid-cols-[1fr_repeat(5,104px)_auto]">
                      <div className="min-w-0">
                        <p className="truncate text-sm font-medium">{model}</p>
                        <Badge variant={configured ? "green" : "amber"} className="mt-1 text-[10px]">
                          {configured ? "Configured" : "Missing rate"}
                        </Badge>
                      </div>
                      <RateInput label="Prompt" value={draft.prompt} onChange={(value) => updateDraft(model, "prompt", value)} />
                      <RateInput label="Completion" value={draft.completion} onChange={(value) => updateDraft(model, "completion", value)} />
                      <RateInput label="Cache" value={draft.cache} onChange={(value) => updateDraft(model, "cache", value)} />
                      <RateInput
                        label="Cache write"
                        value={draft.cacheWrite}
                        placeholder="= Prompt"
                        title="Optional rate for cache-write input. Empty keeps the prompt rate."
                        onChange={(value) => updateDraft(model, "cacheWrite", value)}
                      />
                      <RateInput
                        label="Cache write 1h"
                        value={draft.cacheWrite1h}
                        placeholder="= Cache write"
                        title="Optional rate for 1-hour TTL cache writes. Empty keeps the cache-write rate. 30m and 12h TTL writes use the cache-write rate."
                        onChange={(value) => updateDraft(model, "cacheWrite1h", value)}
                      />
                      <Button
                        variant="outline"
                        size="sm"
                        className="h-9"
                        disabled={savingModel === model}
                        onClick={() => void saveRate(model)}
                      >
                        Save
                      </Button>
                    </div>
                    <div>
                      <button
                        type="button"
                        className="text-xs text-muted-foreground underline-offset-2 hover:underline"
                        aria-expanded={showTierRates}
                        onClick={() => setTierRatesOpen((open) => ({ ...open, [model]: !showTierRates }))}
                      >
                        {showTierRates ? "Hide service tier rates" : "Service tier rates"}
                      </button>
                      {showTierRates ? (
                        <div className="mt-2 space-y-2">
                          {SERVICE_TIERS.map((tier) => (
                            <div key={tier.value} className="grid items-end gap-3 md:grid-cols-[1fr_repeat(4,104px)]">
                              <p className="text-xs text-muted-foreground">{tier.label} <span className="hidden md:inline">· {tier.description}</span></p>
                              {SERVICE_TIER_RATE_FIELDS.map((field) => {
                                const key = serviceTierDraftField(tier.value, field.suffix)
                                return (
                                  <RateInput
                                    key={key}
                                    label={`${tier.label} ${field.label.toLowerCase()}`}
                                    value={draft[key]}
                                    placeholder={field.placeholder}
                                    title={field.title(tier.label)}
                                    onChange={(value) => updateDraft(model, key, value)}
                                  />
                                )
                              })}
                            </div>
                          ))}
                        </div>
                      ) : null}
                    </div>
                  </div>
                )
              })
            )}
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
