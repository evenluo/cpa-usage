import { useEffect } from "react"
import { createLazyFileRoute, useNavigate, useSearch } from "@tanstack/react-router"
import { CostRatePanel } from "@/components/reference/cost-rate-panel"
import { KeyAliasPanel } from "@/components/reference/key-alias-panel"
import { TabBar } from "@/components/ui/tab-bar"
import { resolveReferenceTab, type ReferenceTab } from "@/features/reference-data/reference-tabs"
import { useCostRateWorkbench } from "@/features/reference-data/use-cost-rate-workbench"
import { useKeyAliasWorkbench } from "@/features/reference-data/use-key-alias-workbench"

export const Route = createLazyFileRoute("/reference")({
  component: ReferenceRoute,
})

function ReferenceRoute() {
  const search: { tab?: unknown } = useSearch({ from: "/reference" })
  const navigate = useNavigate({ from: "/reference" })
  return (
    <ReferencePage
      tab={resolveReferenceTab(search.tab)}
      onSelectTab={(tab) => void navigate({ search: tab === "aliases" ? {} : { tab } })}
    />
  )
}

export function ReferencePage({ tab, onSelectTab }: { tab: ReferenceTab; onSelectTab: (tab: ReferenceTab) => void }) {
  const aliases = useKeyAliasWorkbench()
  const rates = useCostRateWorkbench()
  const { closeEditor } = rates
  const { cancelEdit } = aliases

  // Edits belong to the tab they started in; leaving it (tab click or browser Back) drops them.
  useEffect(() => {
    if (tab !== "rates") closeEditor()
    if (tab !== "aliases") cancelEdit()
  }, [tab, closeEditor, cancelEdit])

  return (
    <div className="animate-slide-up mx-auto max-w-7xl space-y-6">
      <header className="flex flex-col gap-4 md:flex-row md:items-end md:justify-between">
        <div>
          <h1 className="font-serif text-3xl font-semibold tracking-tight">Reference</h1>
          <p className="mt-1 text-sm text-muted-foreground">Names and prices that turn raw usage into readable dashboards.</p>
        </div>
        <TabBar
          label="Reference sections"
          idPrefix="reference"
          active={tab}
          onSelect={onSelectTab}
          items={[
            { value: "aliases", label: "Aliases" },
            { value: "rates", label: "Cost rates", badge: rates.missingCount ? rates.missingCount : undefined },
          ]}
        />
      </header>
      <div id="reference-panel" role="tabpanel" aria-labelledby={`reference-tab-${tab}`}>
        {tab === "aliases" ? <KeyAliasPanel workbench={aliases} /> : <CostRatePanel workbench={rates} />}
      </div>
    </div>
  )
}
