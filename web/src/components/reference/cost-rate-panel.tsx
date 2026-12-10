import { useState } from "react"
import { RefreshCw } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Sheet } from "@/components/ui/sheet"
import { Skeleton } from "@/components/ui/skeleton"
import { hasStoredServiceTierRates } from "@/features/reference-data/model"
import type { UseCostRateWorkbenchResult } from "@/features/reference-data/use-cost-rate-workbench"
import type { PricingEntry } from "@/types/api"
import { cn } from "@/lib/utils"
import { CostRateEditorSheet } from "./cost-rate-editor-sheet"
import { ReadFailure, RefreshFailure, SearchInput } from "./panel-parts"
import { PriceSyncPanel } from "./price-sync-panel"

const ROW_GRID = "md:grid-cols-[minmax(0,1.6fr)_repeat(5,minmax(0,0.7fr))_minmax(0,0.8fr)_88px]"

export function CostRatePanel({ workbench }: { workbench: UseCostRateWorkbenchResult }) {
  const { read, models, pricingMap, filter, setFilter, missingCount } = workbench
  const [syncOpen, setSyncOpen] = useState(false)
  const canSync = read.status === "ready" || read.status === "empty"

  return (
    <section aria-label="Cost rates" className="space-y-4">
      <div className="flex flex-col gap-3 md:flex-row md:items-end md:justify-between">
        <p className="text-sm text-muted-foreground">
          USD per 1M tokens. Every model seen in usage needs a rate before its Cost can be shown.
        </p>
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <label className="flex items-center gap-2 text-sm text-muted-foreground">
            <input
              type="checkbox"
              checked={filter === "missing"}
              onChange={(event) => setFilter(event.target.checked ? "missing" : "all")}
              className="accent-terracotta-500"
            />
            Missing only{missingCount !== undefined ? ` (${missingCount})` : ""}
          </label>
          <SearchInput name="cost-rate-search" value={workbench.query} onChange={workbench.setQuery} placeholder="Search model" />
          <Button type="button" variant="outline" size="sm" className="h-9" disabled={!canSync} onClick={() => setSyncOpen(true)}>
            <RefreshCw className="mr-1.5 h-3.5 w-3.5" aria-hidden="true" />
            Sync from catalog
          </Button>
        </div>
      </div>

      {read.refreshError ? <RefreshFailure onRetry={read.retry} /> : null}

      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <div className={cn("hidden gap-3 border-b border-border px-4 py-2 text-[11px] font-medium uppercase tracking-wide text-muted-foreground md:grid", ROW_GRID)}>
          <span>Model</span>
          <span className="text-right">Prompt</span>
          <span className="text-right">Completion</span>
          <span className="text-right">Cache read</span>
          <span className="text-right">Cache write</span>
          <span className="text-right">1h write</span>
          <span className="pl-4">Tiers</span>
          <span />
        </div>
        {read.status === "loading" ? (
          <div className="space-y-2 p-4">
            <Skeleton className="h-10 w-full" />
            <Skeleton className="h-10 w-full" />
          </div>
        ) : read.status === "error" ? (
          <ReadFailure message="Couldn't load cost rates" onRetry={read.retry} />
        ) : models.length === 0 ? (
          <p className="p-8 text-center text-sm text-muted-foreground">
            {read.status === "empty" ? "No models have been seen in usage yet" : filter === "missing" && !workbench.query ? "Every model has a cost rate" : "No matches"}
          </p>
        ) : (
          <ul className="divide-y divide-border">
            {models.map((model) => (
              <CostRateRow key={model} model={model} entry={pricingMap.get(model)} onEdit={() => workbench.openEditor(model)} />
            ))}
          </ul>
        )}
      </div>

      <CostRateEditorSheet workbench={workbench} />

      <Sheet
        open={syncOpen}
        onOpenChange={setSyncOpen}
        title="Sync from catalog"
        description="Compare stored rates with a public price catalog. Nothing is saved until you apply the checked rows."
        className="max-w-2xl"
      >
        {syncOpen ? <PriceSyncPanel onApplied={() => setSyncOpen(false)} /> : null}
      </Sheet>
    </section>
  )
}

function CostRateRow({ model, entry, onEdit }: { model: string; entry?: PricingEntry; onEdit: () => void }) {
  const tiers = entry && hasStoredServiceTierRates(entry)
    ? [entry.priority ? "Priority" : null, entry.flex ? "Flex" : null].filter((tier): tier is string => tier !== null)
    : []
  return (
    <li className={cn("grid grid-cols-2 gap-x-3 gap-y-1.5 px-4 py-3 md:items-center", ROW_GRID, !entry && "bg-amber-500/5")}>
      <div className="col-span-2 flex min-w-0 items-center gap-2 md:col-span-1">
        <span className="truncate font-mono text-sm" title={model}>{model}</span>
        {!entry ? <Badge variant="amber" className="shrink-0 px-1.5 py-0 text-[10px]">Missing</Badge> : null}
      </div>
      <Rate missing={!entry} label="Prompt" value={entry?.prompt_price_per_1m} />
      <Rate missing={!entry} label="Completion" value={entry?.completion_price_per_1m} />
      <Rate missing={!entry} label="Cache read" value={entry?.cache_price_per_1m} />
      <Rate missing={!entry} label="Cache write" value={entry?.cache_write_price_per_1m} inherited={entry ? "= prompt" : undefined} />
      <Rate missing={!entry} label="1h write" value={entry?.cache_write_1h_price_per_1m} inherited={entry ? "= write" : undefined} />
      <div className={cn("items-baseline justify-between gap-2 md:block md:pl-4", entry ? "flex" : "hidden")}>
        <span className="text-[11px] uppercase tracking-wide text-muted-foreground md:hidden">Tiers</span>
        <span className="flex flex-wrap gap-1">
          {tiers.length > 0
            ? tiers.map((tier) => <Badge key={tier} variant="blue" className="px-1.5 py-0 text-[10px] dark:text-blue-300">{tier}</Badge>)
            : <span className="text-xs text-muted-foreground">-</span>}
        </span>
      </div>
      <div className="col-span-2 flex justify-end md:col-span-1">
        <Button type="button" size="sm" variant={entry ? "ghost" : "outline"} className="h-8" aria-label={`${entry ? "Edit" : "Set rates"} for ${model}`} onClick={onEdit}>
          {entry ? "Edit" : "Set rates"}
        </Button>
      </div>
    </li>
  )
}

function Rate({ label, value, inherited, missing }: { label: string; value: number | null | undefined; inherited?: string; missing: boolean }) {
  return (
    <div className={cn("items-baseline justify-between gap-2 md:block md:text-right", missing ? "hidden" : "flex")}>
      <span className="text-[11px] uppercase tracking-wide text-muted-foreground md:hidden">{label}</span>
      {value != null ? (
        <span className="text-sm tabular-nums">{value}</span>
      ) : (
        <span className="text-xs text-muted-foreground">{inherited ?? "-"}</span>
      )}
    </div>
  )
}
