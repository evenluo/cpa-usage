import { cleanup, fireEvent, render, screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import { formatDate } from "@/lib/format"

vi.mock("@tanstack/react-router", () => ({
  createLazyFileRoute: () => (options: object) => options,
  useNavigate: () => vi.fn(),
}))

import { CPAInstanceIdentity, CPAInstanceMismatchBanner, IngestionObservations, LiveConcurrency, RollupCoverage } from "./operations.lazy"

afterEach(cleanup)

describe("Operations rollup coverage", () => {
  it("shows existing rollup observations without claiming ingestion freshness or service health", () => {
    render(<RollupCoverage status={{
      rollup_backfill: {
        status: "running",
        covered_bucket_start: "2026-08-31T00:00:00Z",
        target_bucket_start: "2026-08-31T01:00:00Z",
      },
    }} />)

    expect(screen.getByText("Rollup running")).toBeInTheDocument()
    expect(screen.getByText(/Coverage through/)).toBeInTheDocument()
    expect(screen.getByText(/Target/)).toBeInTheDocument()
    expect(screen.queryByText(/usage sync/i)).not.toBeInTheDocument()
    expect(screen.queryByText(/healthy/i)).not.toBeInTheDocument()
  })
})

describe("Operations ingestion observations", () => {
  it("keeps manual sync separate from populated local observations", () => {
    render(<IngestionObservations
      isLoading={false}
      isError={false}
      metrics={{
        redis_inbox_pending: 2,
        redis_events_last_processed_at: "2026-09-07T01:02:03Z",
        redis_events_processing_rate_per_minute: 0,
        redis_events_processed_total: 0,
        redis_events_processed_batches_total: 0,
        poller_running: true,
        poller_sync_running: false,
      }}
    />)

    expect(screen.getByText("Ingestion")).toBeInTheDocument()
    expect(screen.getByText("0 events/min")).toBeInTheDocument()
    expect(screen.getByText(/0 events in 0 batches/i)).toBeInTheDocument()
    expect(screen.getByText("Idle")).toBeInTheDocument()
    expect(screen.getByText(formatDate("2026-09-07T01:02:03Z"))).toBeInTheDocument()
    expect(screen.getByText("Local process metrics")).toBeInTheDocument()
    expect(screen.queryByText(/last manual sync/i)).not.toBeInTheDocument()
  })

  it("makes a failed metrics request explicit", () => {
    render(<IngestionObservations isLoading={false} isError metrics={undefined} />)

    expect(screen.getByText("Ingestion metrics unavailable")).toBeInTheDocument()
    expect(screen.getByText("Couldn't load metrics.")).toBeInTheDocument()
  })
})

describe("Operations CPA instance guard", () => {
  it("renders nothing unless a different instance answered", () => {
    const { container } = render(<CPAInstanceMismatchBanner instance={{ state: "verified", bound_server_id: "20fb88e4-73ab" }} isPending={false} onConfirm={vi.fn()} />)
    expect(container).toBeEmptyDOMElement()
  })

  it("lets the operator keep the binding or switch only after confirming", () => {
    const onConfirm = vi.fn()
    render(<CPAInstanceMismatchBanner
      instance={{ state: "mismatch", bound_server_id: "aaaaaaaa-1111", observed_server_id: "bbbbbbbb-2222" }}
      isPending={false}
      onConfirm={onConfirm}
    />)

    expect(screen.getByRole("alert")).toHaveTextContent("A different CPA instance is answering")
    expect(screen.getByRole("alert")).toHaveTextContent("server.server-id: aaaaaaaa-1111")
    fireEvent.click(screen.getByRole("button", { name: "Keep aaaaaaaa and retry" }))
    expect(onConfirm).toHaveBeenLastCalledWith("aaaaaaaa-1111")

    fireEvent.click(screen.getByRole("button", { name: "Switch to bbbbbbbb" }))
    expect(onConfirm).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole("button", { name: "Confirm switch" }))
    expect(onConfirm).toHaveBeenLastCalledWith("bbbbbbbb-2222")
  })

  it("offers only keeping the binding when the answering CPA has no identity", () => {
    render(<CPAInstanceMismatchBanner instance={{ state: "mismatch", bound_server_id: "aaaaaaaa-1111" }} isPending={false} onConfirm={vi.fn()} />)
    expect(screen.getByRole("alert")).toHaveTextContent("without server identity")
    expect(screen.getByRole("alert")).not.toHaveTextContent("server.server-id")
    expect(screen.getByRole("button", { name: "Keep aaaaaaaa and retry" })).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /Switch to/ })).not.toBeInTheDocument()
  })

  it("explains an unverifiable older CPA without claiming a mismatch", () => {
    render(<CPAInstanceIdentity instance={{ state: "unsupported" }} isLoading={false} isError={false} />)
    expect(screen.getByText("Not verifiable")).toBeInTheDocument()
    expect(screen.getByText(/v8\.1\.0/)).toBeInTheDocument()
  })
})

describe("Operations live concurrency", () => {
  const now = new Date("2026-12-05T06:30:00Z")

  it("shows totals, oldest age and provider breakdown", () => {
    render(<LiveConcurrency
      isLoading={false}
      isError={false}
      now={now}
      payload={{ supported: true, in_flight: 4, oldest_started_at: "2026-12-05T06:29:30Z", by_provider: [{ provider: "claude", in_flight: 3 }, { provider: "codex", in_flight: 1 }], observed_at: "2026-12-05T06:30:00Z" }}
    />)
    expect(screen.getByText("4")).toBeInTheDocument()
    expect(screen.getByText("Oldest running 30s")).toBeInTheDocument()
    expect(screen.getByRole("list", { name: "In-flight requests by provider" })).toHaveTextContent("claude3")
  })

  it("says ingestion is paused on an instance mismatch", () => {
    render(<LiveConcurrency isLoading={false} isError now={now} isInstanceMismatch payload={undefined} />)
    expect(screen.getByText("Paused: a different CPA instance is answering.")).toBeInTheDocument()
  })

  it("keeps an older CPA distinct from zero concurrency", () => {
    render(<LiveConcurrency isLoading={false} isError={false} now={now} payload={{ supported: false, in_flight: 0, by_provider: [], observed_at: "2026-12-05T06:30:00Z" }} />)
    expect(screen.getByText("Requires CPA v8.0.70 or later.")).toBeInTheDocument()
    expect(screen.queryByText("0")).not.toBeInTheDocument()
  })
})
