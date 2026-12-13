import { cleanup, render, screen } from "@testing-library/react"
import { afterEach, describe, expect, it } from "vitest"
import type { UsageEvent } from "@/types/api"
import { RequestEvidenceEvent } from "./request-evidence-event"

const event: UsageEvent = {
  timestamp: "2026-07-14T12:00:00+08:00",
  model: "gpt-5",
  model_alias: "gpt-5-requested",
  endpoint: "/v1/responses",
  request_id: "req-123",
  status_code: 200,
  executor_type: "openai",
  reasoning_effort: "high",
  source: "Codex",
  auth_index: "agent-codex",
  failed: false,
  latency_ms: 1_000,
  ttft_ms: 100,
  attempt_facts: {
    generate: true, stream: null, request_service_tier: "priority", response_service_tier: null, effective_service_tier: null, upstream_service_tier: null, response_model: null, upstream_cost: null, output_tps: 42, end_to_end_output_tps: 31.5,
    accounting: {
      state: "valid", quality: "complete",
      total_tokens: 100,
      input: { total_tokens: 50, uncached_tokens: 44, cache_read_tokens: 5, cache_write_tokens: 1, cache_write_5m_tokens: null, cache_write_1h_tokens: null },
      output: { total_tokens: 50, non_reasoning_tokens: 46, reasoning_tokens: 4 },
      unclassified_tokens: 0,
    },
  },
}

afterEach(cleanup)

describe("RequestEvidenceEvent", () => {
  it("replaces the visible latest-request label with the synchronized signal", () => {
    render(<RequestEvidenceEvent event={event} label="Latest request" syncState="synced" />)

    expect(screen.getByRole("region", { name: "Latest request" })).toBeInTheDocument()
    expect(screen.getByRole("status")).toHaveTextContent("Live")
    expect(screen.queryByText("Latest request")).not.toBeInTheDocument()
  })

  it("announces the active synchronized refresh", () => {
    render(<RequestEvidenceEvent event={event} label="Latest request" syncState="refreshing" />)

    expect(screen.getByRole("status")).toHaveTextContent("Updating")
  })

  it("keeps the static label for request drill-down", () => {
    render(<RequestEvidenceEvent event={event} label="Selected attempt" detail />)

    expect(screen.getByText("Selected attempt")).toBeInTheDocument()
    expect(screen.getByText("Alias")).toBeInTheDocument()
    expect(screen.queryByText("Requested model")).not.toBeInTheDocument()
    expect(screen.queryByRole("status")).not.toBeInTheDocument()
    expect(screen.getByText("gpt-5-requested")).toBeInTheDocument()
    expect(screen.getByText("gpt-5")).toBeInTheDocument()
    expect(screen.getByText("/v1/responses")).toBeInTheDocument()
    expect(screen.getByText("req-123")).toBeInTheDocument()
    expect(screen.getAllByText("50")).toHaveLength(2)
    expect(screen.getByText("42.0 tok/s")).toBeInTheDocument()
    expect(screen.getByText("E2E TPS").nextElementSibling).toHaveTextContent("31.5 tok/s")
    expect(screen.getByText("4")).toBeInTheDocument()
    expect(screen.getByText("0")).toBeInTheDocument()
    expect(screen.getByText("5")).toBeInTheDocument()
    expect(screen.getByText("1")).toBeInTheDocument()
    expect(screen.getByText("200")).toBeInTheDocument()
    expect(screen.getByText("high")).toBeInTheDocument()
    expect(screen.getByText("priority")).toBeInTheDocument()
    expect(screen.queryByText("Accounting version")).not.toBeInTheDocument()
    expect(screen.queryByText("Token schema version")).not.toBeInTheDocument()
    expect(screen.queryByText("Generic cached tokens")).not.toBeInTheDocument()
    expect(screen.getByText("Generate")).toBeInTheDocument()
    expect(screen.getByText("Yes")).toBeInTheDocument()
    expect(screen.getByText("Stream")).toBeInTheDocument()
    expect(screen.getByText("Unknown")).toBeInTheDocument()
  })

  it.each([
    [{ failure_code: "stream_truncated" }, "stream_truncated"],
    [{ failure_code: "" }, "None"],
    [{}, "-"],
  ])("shows the recorded CPA failure code %o", (failure, expected) => {
    render(<RequestEvidenceEvent event={{ ...event, failed: true, status_code: 502, ...failure }} label="Selected attempt" detail />)

    expect(screen.getByText("CPA failure code").nextElementSibling).toHaveTextContent(expected)
  })

  it("shows qualified canonical facts, independent tiers and explicit execution absence without estimating TPS", () => {
    render(<RequestEvidenceEvent label="Selected attempt" detail event={{
      ...event,
      attempt_facts: {
        generate: false, stream: null, request_service_tier: "priority", response_service_tier: "default", effective_service_tier: null, upstream_service_tier: null, response_model: null, upstream_cost: null, output_tps: null, end_to_end_output_tps: null,
        accounting: {
          state: "valid", quality: "inconsistent",
          total_tokens: 999,
          input: { total_tokens: 100, uncached_tokens: 70, cache_read_tokens: 20, cache_write_tokens: 10, cache_write_5m_tokens: null, cache_write_1h_tokens: null },
          output: { total_tokens: 50, non_reasoning_tokens: 40, reasoning_tokens: 10 },
          unclassified_tokens: 5,
        },
      },
    }} />)
    const value = (label: string) => screen.getByText(label).nextElementSibling
    expect(value("Token data status")).toHaveTextContent("Available")
    expect(value("Reported quality")).toHaveTextContent("inconsistent")
    expect(value("Total tokens")).toHaveTextContent("999")
    expect(value("Requested service tier")).toHaveTextContent("priority")
    expect(value("Response service tier")).toHaveTextContent("default")
    expect(value("Generate")).toHaveTextContent("No")
    expect(value("Stream")).toHaveTextContent("Unknown")
    expect(value("Output TPS")).toHaveTextContent("-")
    expect(value("E2E TPS")).toHaveTextContent("-")
  })

  it("does not synthesize canonical facts or response tier for historical evidence", () => {
    render(<RequestEvidenceEvent event={{ ...event, attempt_facts: {
      generate: null, stream: null, request_service_tier: null, response_service_tier: null, effective_service_tier: null, upstream_service_tier: null, response_model: null, upstream_cost: null, output_tps: null, end_to_end_output_tps: null,
      accounting: {
        state: "absent", quality: null, total_tokens: null,
        input: { total_tokens: null, uncached_tokens: null, cache_read_tokens: null, cache_write_tokens: null, cache_write_5m_tokens: null, cache_write_1h_tokens: null },
        output: { total_tokens: null, non_reasoning_tokens: null, reasoning_tokens: null },
        unclassified_tokens: null,
      },
    } }} label="Historical attempt" detail />)
    for (const label of ["Requested service tier", "Response service tier", "Total tokens", "Reported quality"]) {
      expect(screen.getByText(label).nextElementSibling).toHaveTextContent("-")
    }
    for (const label of ["Generate", "Stream"]) {
      expect(screen.getByText(label).nextElementSibling).toHaveTextContent("Unknown")
    }
    expect(screen.getByText("Output TPS").nextElementSibling).toHaveTextContent("-")
  })

  it("shows CPA v8 tiers, upstream model, cache-write TTL split and BYOK cost without summing it", () => {
    render(<RequestEvidenceEvent label="Selected attempt" detail event={{
      ...event,
      attempt_facts: {
        ...event.attempt_facts,
        effective_service_tier: "priority", upstream_service_tier: "flex", response_model: "gpt-5-2026-11-01",
        upstream_cost: { cost_usd: 0.0042, is_byok: true, upstream_inference_cost_usd: 0.084 },
        accounting: {
          ...event.attempt_facts.accounting,
          input: { ...event.attempt_facts.accounting.input, cache_write_5m_tokens: 0, cache_write_1h_tokens: 1 },
        },
      },
    }} />)
    const value = (label: string) => screen.getByText(label).nextElementSibling
    expect(value("Sent service tier")).toHaveTextContent("priority")
    expect(value("Upstream usage tier")).toHaveTextContent("flex")
    expect(value("Upstream model")).toHaveTextContent("gpt-5-2026-11-01 (differs from gpt-5)")
    expect(value("Upstream-reported cost")).toHaveTextContent("$0.0042 · BYOK · provider billed $0.084 separately")
    expect(value("Cache write 5m")).toHaveTextContent("0")
    expect(value("Cache write 1h")).toHaveTextContent("1")
  })
})
