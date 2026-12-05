import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { describe, expect, it, vi } from "vitest"
import type { UsageDashboardSurfaces } from "@/features/usage-intelligence/surfaces"
import type { Insight } from "@/types/api"

vi.mock("@/components/charts/health-grid", () => ({ HealthGrid: () => null }))
vi.mock("@/components/intelligence/request-evidence", () => ({ RequestEvidence: () => null }))
vi.mock("@/components/intelligence/failure-distribution", () => ({ FailureDistribution: () => <div>Failure detail owner</div> }))
vi.mock("@/components/intelligence/model-mappings", () => ({ ModelMappings: () => null }))
vi.mock("@/components/intelligence/attempt-performance", () => ({ AttemptPerformance: () => <div>Performance comparison owner</div> }))

import { DashboardAttention, DashboardInsights } from "./dashboard-attention"

function makeSurfaces(insights: UsageDashboardSurfaces["insights"]): UsageDashboardSurfaces {
  return {
    core: { status: "empty", data: undefined },
    kpis: { status: "empty" },
    trend: { status: "empty", data: [] },
    leaderboard: { status: "empty", data: [] },
    modelMix: { status: "empty", data: [] },
    insights,
    heatmap: { status: "empty", data: undefined },
    requestHealth: { status: "empty", data: undefined },
  }
}

function attention(surfaces: UsageDashboardSurfaces) {
  return {
    element: (
      <DashboardAttention
        surfaces={surfaces}
        requestEvidenceProvider=""
        isRequestEvidenceLoading={false}
        isRequestEvidenceRefreshing={false}
        requestEvidenceError={null}
        isFailureDistributionLoading={false}
        failureDistributionError={null}
        isModelMappingsSummaryLoading={false}
        modelMappingsSummaryError={null}
        isModelMappingDetailsLoading={false}
        modelMappingDetailsError={null}
        onModelMappingsExpandedChange={vi.fn()}
        performanceProvidersError={null}
        onRetryPerformanceProviders={vi.fn()}
        attemptPerformanceProvider="claude"
        attemptPerformanceProviders={["claude"]}
        onSelectPerformanceProvider={vi.fn()}
        isAttemptPerformanceLoading={false}
        attemptPerformanceError={null}
        onRetryRequestHealth={vi.fn()}
        onRetryRequestEvidence={vi.fn()}
        onRetryFailureDistribution={vi.fn()}
        onRetryModelMappingsSummary={vi.fn()}
        onRetryModelMappingDetails={vi.fn()}
        onRetryAttemptPerformance={vi.fn()}
      />
    ),
  }
}

const sampleInsight: Insight = {
  type: "failure_concentration",
  severity: "amber",
  title: "Failures cluster",
  detail: "5xx on one account",
  subject: "account",
  metric_label: "failures",
  metric_value: 3,
  count: 3,
  cost_status: "available",
}

describe("DashboardAttention", () => {
  it("puts performance first and failure detail inside Attempt Health", () => {
    render(attention(makeSurfaces({ status: "empty", data: [] })).element)
    const performance = screen.getByText("Performance comparison owner")
    const health = screen.getByRole("heading", { name: "Attempt Health" })
    expect(performance.compareDocumentPosition(health) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(health.closest(".rounded-xl")).toContainElement(screen.getByText("Failure detail owner"))
  })

  it("no longer owns the insight rail", () => {
    render(attention(makeSurfaces({ status: "ready", data: [sampleInsight] })).element)

    expect(screen.queryByText("Failures cluster")).not.toBeInTheDocument()
  })
})

describe("DashboardInsights", () => {
  it("renders the insight rail when attention signals are ready", () => {
    render(<DashboardInsights surfaces={makeSurfaces({ status: "ready", data: [sampleInsight] })} onRetryCore={vi.fn()} showError />)

    expect(screen.getByText("Failures cluster")).toBeInTheDocument()
    expect(screen.queryByText(/Warnings for the selected range/)).not.toBeInTheDocument()
  })

  it("names the selected range where the range controls are hidden", () => {
    render(<DashboardInsights surfaces={makeSurfaces({ status: "ready", data: [sampleInsight] })} onRetryCore={vi.fn()} showError rangeLabel="7 days" />)

    expect(screen.getByText("Warnings for the selected range: 7 days")).toBeInTheDocument()
  })

  it.each(["loading", "empty"] as const)("renders nothing while insights are %s", (status) => {
    const { container } = render(<DashboardInsights surfaces={makeSurfaces({ status, data: [] })} onRetryCore={vi.fn()} showError />)

    expect(container).toBeEmptyDOMElement()
  })

  it("wires the insight error retry to the core analytics retry", async () => {
    const onRetryCore = vi.fn()
    render(<DashboardInsights surfaces={makeSurfaces({ status: "error", data: [] })} onRetryCore={onRetryCore} showError />)

    await userEvent.click(screen.getByRole("button", { name: "Retry" }))

    expect(onRetryCore).toHaveBeenCalledTimes(1)
  })

  it("leaves the error to the core usage card when asked", () => {
    const { container } = render(<DashboardInsights surfaces={makeSurfaces({ status: "error", data: [] })} onRetryCore={vi.fn()} showError={false} />)

    expect(container).toBeEmptyDOMElement()
  })
})
