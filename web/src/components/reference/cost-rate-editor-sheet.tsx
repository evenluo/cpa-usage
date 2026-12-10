import { useState } from "react"
import { ChevronDown } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Sheet } from "@/components/ui/sheet"
import {
  costRateDraftFromEntry,
  hasStoredServiceTierRates,
  isCostRateDraftChanged,
  SERVICE_TIER_RATE_FIELDS,
  SERVICE_TIERS,
  serviceTierDraftField,
  type CostRateDraft,
} from "@/features/reference-data/model"
import type { UseCostRateWorkbenchResult } from "@/features/reference-data/use-cost-rate-workbench"
import type { PricingEntry } from "@/types/api"
import { RateInput } from "./rate-input"

export function CostRateEditorSheet({ workbench }: { workbench: UseCostRateWorkbenchResult }) {
  const model = workbench.editingModel
  if (model === null) return null
  // Keyed so each opened model starts from its stored rates.
  return <CostRateEditor key={model} model={model} entry={workbench.pricingMap.get(model)} workbench={workbench} />
}

function CostRateEditor({ model, entry, workbench }: { model: string; entry?: PricingEntry; workbench: UseCostRateWorkbenchResult }) {
  const [baseline] = useState(() => costRateDraftFromEntry(entry))
  const [draft, setDraft] = useState(baseline)
  const [tiersOpen, setTiersOpen] = useState(() => hasStoredServiceTierRates(entry))
  const changed = isCostRateDraftChanged(draft, baseline)
  const set = (field: keyof CostRateDraft) => (value: string) => setDraft((current) => ({ ...current, [field]: value }))

  const save = async () => {
    if (await workbench.saveRate(model, draft)) workbench.closeEditor(model)
  }

  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !workbench.saving) workbench.closeEditor()
      }}
      dismissible={!changed}
      title={<span className="font-mono text-lg">{model}</span>}
      description={entry ? "Edit the rates used to calculate Cost for this model." : "This model has no rate yet, so its usage shows no Cost."}
      footer={
        <div className="flex items-center justify-between gap-3">
          <span className="text-xs text-muted-foreground">{changed ? "Unsaved changes" : entry ? "No changes" : ""}</span>
          <div className="flex gap-2">
            <Button type="button" variant="ghost" size="sm" disabled={workbench.saving} onClick={() => workbench.closeEditor()}>
              {changed ? "Discard" : "Close"}
            </Button>
            <Button type="button" size="sm" disabled={!changed || workbench.saving} onClick={() => void save()}>
              {workbench.saving ? "Saving…" : "Save rates"}
            </Button>
          </div>
        </div>
      }
    >
      <form
        className="space-y-6"
        onSubmit={(event) => {
          event.preventDefault()
          if (changed && !workbench.saving) void save()
        }}
      >
        {/* Inputs lock while saving so the saved draft is exactly what the editor shows when it closes. */}
        <fieldset disabled={workbench.saving} className="space-y-6">
        <fieldset className="space-y-3">
          <legend className="text-sm font-semibold">Standard rates <span className="font-normal text-muted-foreground">· required, USD per 1M tokens</span></legend>
          <div className="grid grid-cols-3 gap-3">
            <RateInput label="Prompt" value={draft.prompt} onChange={set("prompt")} />
            <RateInput label="Completion" value={draft.completion} onChange={set("completion")} />
            <RateInput label="Cache read" value={draft.cache} onChange={set("cache")} />
          </div>
        </fieldset>

        <fieldset className="space-y-3">
          <legend className="text-sm font-semibold">Cache writes <span className="font-normal text-muted-foreground">· optional</span></legend>
          <div className="grid grid-cols-2 gap-3">
            <RateInput label="Cache write" value={draft.cacheWrite} placeholder="= Prompt" onChange={set("cacheWrite")} />
            <RateInput label="Cache write 1h" value={draft.cacheWrite1h} placeholder="= Cache write" onChange={set("cacheWrite1h")} />
          </div>
          <p className="text-xs text-muted-foreground">
            Empty cache write uses the prompt rate. Empty 1h write uses the cache write rate. 30m and 12h TTL writes use the cache write rate.
          </p>
        </fieldset>

        <fieldset className="space-y-3">
          <legend className="w-full">
            <button
              type="button"
              aria-expanded={tiersOpen}
              onClick={() => setTiersOpen((open) => !open)}
              className="flex w-full items-center justify-between text-sm font-semibold"
            >
              <span>
                Service tier rates <span className="font-normal text-muted-foreground">· optional</span>
                {!tiersOpen && hasStoredServiceTierRates(entry) ? <Badge variant="blue" className="ml-2 px-1.5 py-0 text-[10px]">Set</Badge> : null}
              </span>
              <ChevronDown className={`h-4 w-4 text-muted-foreground transition-transform ${tiersOpen ? "rotate-180" : ""}`} aria-hidden="true" />
            </button>
          </legend>
          {tiersOpen ? (
            <div className="space-y-4">
              <p className="text-xs text-muted-foreground">
                For attempts billed at a non-standard tier. Each empty field falls back to the matching standard rate.
              </p>
              {SERVICE_TIERS.map((tier) => (
                <div key={tier.value} className="space-y-2 rounded-lg border border-border p-3">
                  <p className="text-sm font-medium">{tier.label} <span className="text-xs font-normal text-muted-foreground">· {tier.description}</span></p>
                  <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                    {SERVICE_TIER_RATE_FIELDS.map((field) => {
                      const key = serviceTierDraftField(tier.value, field.suffix)
                      return (
                        <RateInput
                          key={key}
                          label={field.label}
                          ariaLabel={`${tier.label} ${field.label.toLowerCase()}`}
                          value={draft[key]}
                          placeholder={field.placeholder}
                          title={field.title(tier.label)}
                          onChange={set(key)}
                        />
                      )
                    })}
                  </div>
                </div>
              ))}
            </div>
          ) : null}
        </fieldset>
        <button type="submit" className="hidden" aria-hidden="true" tabIndex={-1} />
        </fieldset>
      </form>
    </Sheet>
  )
}
