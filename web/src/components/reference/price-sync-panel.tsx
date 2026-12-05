import { useState } from "react"
import { useToast } from "@/components/providers/toast-provider"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  countPriceSyncStatuses,
  defaultPriceSyncSelection,
  describePriceSyncChanges,
  isPriceSyncApplicable,
  PRICE_SYNC_SOURCES,
  selectedPriceSyncEntries,
} from "@/features/reference-data/price-sync"
import { useApplyPriceSync, usePriceSyncPreview } from "@/hooks/usePricing"
import type { PriceSyncModel, PriceSyncPreview, PriceSyncSource } from "@/types/api"
import { cn } from "@/lib/utils"

function formatRate(value: number | null): string {
  return value === null ? "-" : String(value)
}

const STATUS_BADGES: Record<PriceSyncModel["status"], { label: string; variant: "green" | "amber" | "outline" }> = {
  new: { label: "New", variant: "green" },
  changed: { label: "Changed", variant: "amber" },
  unchanged: { label: "Unchanged", variant: "outline" },
  not_found: { label: "Not in catalog", variant: "outline" },
}

/**
 * Previews a public price catalog against stored Cost Rates. Nothing is saved
 * until the operator applies the checked rows.
 */
export function PriceSyncPanel() {
  const toast = useToast()
  const [source, setSource] = useState<PriceSyncSource>("litellm")
  const [preview, setPreview] = useState<PriceSyncPreview | null>(null)
  const [selected, setSelected] = useState<Set<string>>(new Set())
  const previewMutation = usePriceSyncPreview()
  const applyMutation = useApplyPriceSync()

  const loadPreview = async () => {
    try {
      const result = await previewMutation.mutateAsync(source)
      setPreview(result)
      setSelected(defaultPriceSyncSelection(result.models))
    } catch {
      setPreview(null)
    }
  }

  const toggle = (model: string) => {
    setSelected((current) => {
      const next = new Set(current)
      if (next.has(model)) next.delete(model)
      else next.add(model)
      return next
    })
  }

  const apply = async () => {
    if (!preview) return
    const entries = selectedPriceSyncEntries(preview.models, selected)
    if (entries.length === 0) return
    const result = await applyMutation.mutateAsync(entries)
    if (result.failed.length === 0) {
      toast.success(`Saved ${result.applied.length} cost rate${result.applied.length === 1 ? "" : "s"}`)
      setPreview(null)
      setSelected(new Set())
      return
    }
    toast.error(`Saved ${result.applied.length}, failed ${result.failed.length}: ${result.failed.map((failure) => failure.model).join(", ")}`)
    setSelected(new Set(result.failed.map((failure) => failure.model)))
  }

  const applicable = preview?.models.filter(isPriceSyncApplicable) ?? []
  const counts = preview ? countPriceSyncStatuses(preview.models) : null
  const notFound = preview?.models.filter((row) => row.status === "not_found").map((row) => row.model) ?? []
  const selectedCount = preview ? selectedPriceSyncEntries(preview.models, selected).length : 0

  return (
    <div className="mb-4 space-y-3 rounded-lg border border-border p-3">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-sm font-medium">Sync from catalog</span>
        <div role="radiogroup" aria-label="Price catalog" className="flex gap-1">
          {PRICE_SYNC_SOURCES.map((option) => (
            <button
              key={option.value}
              type="button"
              role="radio"
              aria-checked={source === option.value}
              title={option.description}
              onClick={() => setSource(option.value)}
              className={cn(
                "rounded-md border px-2 py-1 text-xs",
                source === option.value ? "border-terracotta-500 bg-terracotta-500/10" : "border-border text-muted-foreground",
              )}
            >
              {option.label}
            </button>
          ))}
        </div>
        <Button type="button" size="sm" variant="outline" disabled={previewMutation.isPending} onClick={() => void loadPreview()}>
          {previewMutation.isPending ? "Loading…" : "Preview changes"}
        </Button>
        <span className="text-xs text-muted-foreground">Nothing is saved until you apply.</span>
      </div>

      {previewMutation.isError ? (
        <p className="text-xs text-red-600">Couldn't load the catalog. {previewMutation.error instanceof Error ? previewMutation.error.message : ""}</p>
      ) : null}

      {preview && counts ? (
        <div className="space-y-2">
          <p className="text-xs text-muted-foreground">
            {counts.new} new · {counts.changed} changed · {counts.unchanged} unchanged · {counts.not_found} not in catalog
            {" "}({preview.catalog_models} catalog models, fetched {new Date(preview.fetched_at).toLocaleString()})
          </p>
          {applicable.length === 0 ? (
            <p className="text-sm text-muted-foreground">Stored cost rates already match the catalog.</p>
          ) : (
            <ul className="space-y-2">
              {applicable.map((row) => {
                const badge = STATUS_BADGES[row.status]
                return (
                  <li key={row.model} className="rounded-md border border-border p-2">
                    <label className="flex items-start gap-2">
                      <input
                        type="checkbox"
                        className="mt-1"
                        checked={selected.has(row.model)}
                        onChange={() => toggle(row.model)}
                        aria-label={`Apply catalog rates to ${row.model}`}
                      />
                      <span className="min-w-0 flex-1 space-y-1">
                        <span className="flex flex-wrap items-center gap-2">
                          <span className="truncate text-sm font-medium">{row.model}</span>
                          <Badge variant={badge.variant} className="text-[10px]">{badge.label}</Badge>
                          {row.catalog_key !== row.model ? <span className="text-[10px] text-muted-foreground">from {row.catalog_key}</span> : null}
                        </span>
                        <span className="block text-xs tabular-nums text-muted-foreground">
                          {describePriceSyncChanges(row).map((change) => (
                            <span key={change.field} className="mr-3 inline-block">
                              {change.label} {row.status === "new" ? formatRate(change.to) : `${formatRate(change.from)} → ${formatRate(change.to)}`}
                            </span>
                          ))}
                        </span>
                        {row.notes.map((note) => (
                          <span key={note} className="block text-[11px] text-amber-700 dark:text-amber-300">{note}</span>
                        ))}
                      </span>
                    </label>
                  </li>
                )
              })}
            </ul>
          )}
          {notFound.length > 0 ? (
            <p className="text-[11px] text-muted-foreground">Not in catalog (set manually): {notFound.join(", ")}</p>
          ) : null}
          {applicable.length > 0 ? (
            <div className="flex items-center gap-2">
              <Button type="button" size="sm" disabled={selectedCount === 0 || applyMutation.isPending} onClick={() => void apply()}>
                {applyMutation.isPending ? "Saving…" : `Apply ${selectedCount} selected`}
              </Button>
              <span className="text-xs text-muted-foreground">Changed rows start unchecked so manual rates are kept unless you opt in.</span>
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}
