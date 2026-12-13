import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { apiFetch, apiFetchBlob } from "@/lib/api"
import { buildEventsExportPath, buildEventsPath, downloadUsageEventsCSV, fetchEvents } from "./useEvents"

vi.mock("@/lib/api", () => ({ apiFetch: vi.fn(), apiFetchBlob: vi.fn() }))

const mockedApiFetch = vi.mocked(apiFetch)
const mockedApiFetchBlob = vi.mocked(apiFetchBlob)

beforeEach(() => {
  mockedApiFetch.mockReset()
  mockedApiFetchBlob.mockReset()
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe("fetchEvents", () => {
  it("serializes the shared diagnostic selection and frozen window", () => {
    expect(buildEventsPath("24h", 10, "claude", 1, {
      model: "sonnet", modelAlias: "sonnet-route", account: "auth-1", endpoint: "/v1/messages", status: "4xx",
      requestId: "request-42", minLatencyMS: "500", failureCode: "stream_truncated", windowEnd: "2026-09-07T12:00:00.123456789Z", result: "failed",
    })).toBe("/usage/events?range=24h&page_size=10&page=1&provider=claude&model=sonnet&model_alias=sonnet-route&account=auth-1&endpoint=%2Fv1%2Fmessages&status=4xx&request_id=request-42&min_latency_ms=500&failure_code=stream_truncated&window_end=2026-09-07T12%3A00%3A00.123456789Z&result=failed")
  })

  it("builds an unpaginated CSV route from the same frozen selection", () => {
    expect(buildEventsExportPath("24h", "claude", {
      model: "sonnet", modelAlias: "sonnet-route", account: "auth-1", endpoint: "/v1/messages", status: "4xx",
      requestId: "request-42", minLatencyMS: "500", failureCode: "none", windowEnd: "2026-09-07T12:00:00.123456789Z", result: "failed",
    })).toBe("/usage/events/export?range=24h&provider=claude&model=sonnet&model_alias=sonnet-route&account=auth-1&endpoint=%2Fv1%2Fmessages&status=4xx&request_id=request-42&min_latency_ms=500&failure_code=none&window_end=2026-09-07T12%3A00%3A00.123456789Z&result=failed")
  })

  it("downloads only after the protected CSV response succeeds", async () => {
    const createObjectURL = vi.fn(() => "blob:request-evidence")
    const revokeObjectURL = vi.fn()
    const click = vi.fn()
    const anchor = document.createElement("a")
    vi.spyOn(anchor, "click").mockImplementation(click)
    vi.stubGlobal("URL", { createObjectURL, revokeObjectURL })
    vi.spyOn(document, "createElement").mockReturnValue(anchor)
    mockedApiFetchBlob.mockResolvedValueOnce(new Blob(["header\\n"], { type: "text/csv" }))

    await downloadUsageEventsCSV("/usage/events/export?window_end=2026-09-07T12%3A00%3A00Z")

    expect(mockedApiFetchBlob).toHaveBeenCalledWith("/usage/events/export?window_end=2026-09-07T12%3A00%3A00Z", { headers: { Accept: "text/csv" } })
    expect(click).toHaveBeenCalledOnce()
    expect(revokeObjectURL).toHaveBeenCalledWith("blob:request-evidence")
  })
  it("accepts a populated page and the normalized empty page", async () => {
    const event = {
      timestamp: "2026-08-27T00:00:00Z",
      model: "gpt-5",
      source: "account",
      failed: false,
      latency_ms: 10,
      ttft_ms: 2,
      attempt_facts: {
        generate: true, stream: true, request_service_tier: null, response_service_tier: null, effective_service_tier: null, upstream_service_tier: null, response_model: null, upstream_cost: null, output_tps: 100, end_to_end_output_tps: 80,
        accounting: {
          state: "valid", quality: "complete", total_tokens: 2,
          input: { total_tokens: 1, uncached_tokens: 1, cache_read_tokens: 0, cache_write_tokens: 0, cache_write_5m_tokens: null, cache_write_1h_tokens: null },
          output: { total_tokens: 1, non_reasoning_tokens: 1, reasoning_tokens: 0 }, unclassified_tokens: 0,
        },
      },
    }
    mockedApiFetch
      .mockResolvedValueOnce({ events: [event], total_count: 1, page: 1, page_size: 10, total_pages: 1 })
      .mockResolvedValueOnce({ events: [], total_count: 0, page: 1, page_size: 10, total_pages: 1 })

    await expect(fetchEvents("/events?page=1", 1, 10)).resolves.toMatchObject({ events: [event] })
    await expect(fetchEvents("/events?page=1", 1, 10)).resolves.toMatchObject({ events: [], page: 1 })
  })

  it.each([
    ["missing", undefined],
    ["zero", 0],
    ["fractional", 1.5],
    ["negative", -1],
    ["non-finite", Number.POSITIVE_INFINITY],
  ])("rejects %s page metadata", async (_name, invalidPage) => {
    mockedApiFetch.mockResolvedValueOnce({
      events: [],
      total_count: 0,
      page: invalidPage,
      page_size: 10,
      total_pages: 1,
    })

    await expect(fetchEvents("/events", 1, 10)).rejects.toThrow("invalid page")
  })

  it("rejects inconsistent and missing response fields", async () => {
    mockedApiFetch
      .mockResolvedValueOnce({ events: [], total_count: 0, page: 1, page_size: 10, total_pages: 2 })
      .mockResolvedValueOnce({ total_count: 0, page: 1, page_size: 10, total_pages: 1 })

    await expect(fetchEvents("/events", 1, 10)).rejects.toThrow("inconsistent")
    await expect(fetchEvents("/events", 1, 10)).rejects.toThrow("invalid items")
  })

  it("rejects a normalized empty response when it does not match the requested page", async () => {
    mockedApiFetch.mockResolvedValueOnce({
      events: [],
      total_count: 0,
      page: 1,
      page_size: 10,
      total_pages: 1,
    })

    await expect(fetchEvents("/events?page=7", 7, 10)).rejects.toThrow("page 1 while page 7 was requested")
  })

  it("rejects a short populated event page instead of publishing partial evidence", async () => {
    mockedApiFetch.mockResolvedValueOnce({
      events: [{
        timestamp: "2026-08-27T00:00:00Z",
        model: "gpt-5",
        source: "account",
        failed: false,
        latency_ms: 10,
        ttft_ms: 2,
        attempt_facts: {
          generate: true, stream: true, request_service_tier: null, response_service_tier: null, effective_service_tier: null, upstream_service_tier: null, response_model: null, upstream_cost: null, output_tps: 100, end_to_end_output_tps: 80,
          accounting: {
            state: "valid", quality: "complete", total_tokens: 2,
            input: { total_tokens: 1, uncached_tokens: 1, cache_read_tokens: 0, cache_write_tokens: 0, cache_write_5m_tokens: null, cache_write_1h_tokens: null },
            output: { total_tokens: 1, non_reasoning_tokens: 1, reasoning_tokens: 0 }, unclassified_tokens: 0,
          },
        },
      }],
      total_count: 2,
      page: 1,
      page_size: 10,
      total_pages: 1,
    })

    await expect(fetchEvents("/events", 1, 10)).rejects.toThrow("incomplete page item count")
  })
})
