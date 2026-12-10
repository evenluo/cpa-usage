export type ReferenceReadStatus = "loading" | "error" | "empty" | "ready"

export interface ReferenceReadState {
  status: ReferenceReadStatus
  refreshError?: unknown
  retry: () => void
}

/** Separates first-load failure (no data) from a failed refresh that keeps showing cached data. */
export function buildReferenceReadState<T>(input: {
  data: T | undefined
  isLoading: boolean
  error: unknown
  isEmpty: (data: T) => boolean
  retry: () => void
}): ReferenceReadState {
  if (input.data === undefined) {
    if (input.isLoading) return { status: "loading", retry: input.retry }
    if (input.error) return { status: "error", retry: input.retry }
    return { status: "empty", retry: input.retry }
  }
  const status = input.isEmpty(input.data) ? "empty" : "ready"
  return input.error
    ? { status, refreshError: input.error, retry: input.retry }
    : { status, retry: input.retry }
}
