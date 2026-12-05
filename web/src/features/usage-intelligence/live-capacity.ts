import type { AuthRenewalObservation, CredentialErrorObservation, KeyIdentity, PassiveModelQuotaObservation, PassiveQuotaObservation, QuotaObservationsResponse, QuotaRow, QuotaWindow } from "@/types/api"
import type { LiveCapacityTaskState } from "@/hooks/useQuota"

export type LiveCapacityStatus = "observed" | "no_observation" | "refreshing" | "failed" | "unsupported"
export type ProviderKind = "antigravity" | "claude" | "codex" | "gemini-cli" | "kimi" | "unsupported"
export type LiveCapacityPlanTone = "priority" | "ordinary" | "none"
export type LiveCapacityAccountStateTone = "green" | "amber" | "red" | "muted"

export interface LiveCapacityAccountState {
  kind: NonNullable<KeyIdentity["status"]> | "not_reported"
  label: string
  explanation: string
  tone: LiveCapacityAccountStateTone
}

export interface LiveCapacityRow {
  id: number
  authIndex: string
  provider: string
  providerKind: ProviderKind
  providerLabel: string
  type: string
  name: string
  alias: string
  displayName: string
  disabled: boolean
  unavailable: boolean | null
  accountState: LiveCapacityAccountState
  status: LiveCapacityStatus
  refreshPhase?: "starting" | "queued" | "running"
  /** Humanized refresh-failure label for the attention tooltip; only set for failed rows. */
  errorLabel?: string
  error?: string
  fiveHour?: LiveCapacityMetric
  weekly?: LiveCapacityMetric
  additionalMetrics: LiveCapacityMetric[]
  planType: string
  planLabel?: string
  planTone: LiveCapacityPlanTone
  priorityLabel?: string
  isPriorityAccount: boolean
  isConstrained: boolean
  observedAt?: string
  metadataObservedAt?: string | null
  lastRefresh?: string | null
  nextRetryAfter?: string | null
  authRenewal?: AuthRenewalObservation | null
  credentialError?: CredentialErrorObservation | null
  passiveQuota?: LiveCapacityPassiveObservation
  passiveModelQuotas: LiveCapacityPassiveModelObservation[]
  /** Subscription start, exposed only while still in the future. */
  activeStart?: string | null
  activeUntil?: string | null
}

export interface LiveCapacityPassiveObservation {
  source: "cpa_passive"
  observedAt: string
  activeLimit?: string
  metrics: LiveCapacityMetric[]
}

export interface LiveCapacityPassiveModelObservation extends LiveCapacityPassiveObservation {
  model: string
}

export interface LiveCapacityCredit {
  balance?: string
  hasCredits?: boolean
  unlimited?: boolean
  overageLimitReached?: boolean
  allowed?: boolean
  limitReached?: boolean
}

export interface LiveCapacityNotice {
  label: string
  tone: "red" | "amber" | "muted"
  description?: string
}

export function requiresAccountSignIn(observation: AuthRenewalObservation | null | undefined): boolean {
  return observation?.requires_sign_in === true || observation?.renewal_state === "sign_in_required" || observation?.renewal_state === "expired_sign_in_required"
}

/**
 * The CPA error event is the current account state only while no later
 * metadata snapshot exists; it is kept as evidence either way.
 */
export function currentCredentialError(row: Pick<LiveCapacityRow, "credentialError" | "metadataObservedAt">): CredentialErrorObservation | null {
  const event = row.credentialError
  if (!event) return null
  if (!row.metadataObservedAt) return event
  return Date.parse(event.occurred_at) > Date.parse(row.metadataObservedAt) ? event : null
}

export function credentialErrorQuotaExceeded(event: CredentialErrorObservation): boolean {
  return event.quota?.exceeded === true || event.model_state?.quota?.exceeded === true
}

export function accountNotices(row: LiveCapacityRow): LiveCapacityNotice[] {
  const notices: LiveCapacityNotice[] = []
  const signIn = requiresAccountSignIn(row.authRenewal)
  const retry = row.authRenewal?.renewal_state === "retry_scheduled"
  if (signIn) notices.push({ label: "Sign in required", tone: "red", description: "Re-authenticate on this CPA instance." })
  if (row.unavailable === true) notices.push({ label: "Unavailable", tone: "red" })
  if (row.accountState.kind !== "active" && row.accountState.kind !== "not_reported" && row.accountState.kind !== "unknown" && row.accountState.kind !== "other"
    && !(row.disabled && row.accountState.kind === "disabled") && !((signIn || retry) && row.accountState.kind === "error")) {
    notices.push({ label: `CPA: ${row.accountState.label}`, tone: row.accountState.tone === "green" ? "muted" : row.accountState.tone })
  }
  if (retry && !signIn) notices.push({ label: "Renewal retry scheduled", tone: "amber", description: "Credential renewal retry scheduled." })
  const credentialError = currentCredentialError(row)
  if (credentialError && credentialErrorQuotaExceeded(credentialError)) {
    const model = credentialError.quota?.exceeded ? null : credentialError.model_state?.name
    notices.push({
      label: model ? `Quota cooldown: ${model}` : "Quota cooldown",
      tone: "amber",
      description: "Reported by the latest CPA error event; recovery time is the earliest retry, not a guarantee.",
    })
  }
  return notices
}

export function renewalRecordLabel(observation: AuthRenewalObservation): string {
  switch (observation.renewal_state) {
    case "awaiting_first_renewal": return "Renewal not yet verified"
    case "renewal_verified": return "Renewal verified"
    case "sign_in_required":
    case "expired_sign_in_required": return "Sign in required"
    case "retry_scheduled": return "Renewal retry scheduled"
    default: return observation.renewal_state ? `Renewal: ${observation.renewal_state}` : "Renewal state not reported"
  }
}

export interface LiveCapacityMetric {
  /** Provider label retained for matching observations of the same quota window. */
  label: string
  displayLabel?: string
  description?: string
  valueLabel: string
  /** Absolute reset instant reported by the provider, when present. */
  resetAt?: string
  /** Provider-reported seconds until reset, anchored to the observation time. */
  resetAfterSeconds?: number
  progress: number | null
  tone: "green" | "amber" | "red" | "muted"
  /** Window length in seconds; derived from window.seconds (Codex) or duration+unit (Kimi). */
  windowSeconds?: number
  /** An explicitly named Codex Reserve limit, never inferred from a model or metered feature. */
  isLunaReserve?: boolean
  /** The Codex account credit balance, shared by manual and passive readings. */
  credit?: LiveCapacityCredit
}

export type CapacityWindowRole = "short" | "long" | "unknown"

export interface CapacityEntry {
  metric: LiveCapacityMetric
  source: "probe" | "reported"
  observedAt?: string
  /** Window role driving the merge key; null for rows without window semantics (credits, retry hints). */
  windowRole: CapacityWindowRole | null
  isBaseWindow: boolean
}

const PROVIDER_KIND_LABELS: Record<ProviderKind, string> = {
  antigravity: "Antigravity",
  claude: "Claude",
  codex: "Codex",
  "gemini-cli": "Gemini CLI",
  kimi: "Kimi",
  unsupported: "Unsupported",
}

const PROVIDER_KIND_ALIASES: Record<string, ProviderKind> = {
  antigravity: "antigravity",
  claude: "claude",
  codex: "codex",
  "gemini-cli": "gemini-cli",
  kimi: "kimi",
}

export function buildLiveCapacityRows(input: {
  identities: KeyIdentity[]
  observations?: QuotaObservationsResponse
  taskStates?: Record<string, LiveCapacityTaskState>
}): LiveCapacityRow[] {
  const observationsByAuthIndex = new Map((input.observations?.items ?? []).map((item) => [item.id, item]))
  const taskStates = input.taskStates ?? {}

  return input.identities
    .map((identity) => {
      const taskState = taskStates[identity.identity]
      const providerKind = providerKindFromIdentity(identity)
      const supported = providerKind !== "unsupported"
      const observation = observationsByAuthIndex.get(identity.identity)
      const quotaRows = observation?.quota ?? []
      const fiveHour = findQuotaWindow(quotaRows, "5h")
      const weekly = findQuotaWindow(quotaRows, "weekly")
      const additionalMetrics = quotaRows
        .filter((row) => row !== fiveHour && row !== weekly)
        .map((row) => metricFromQuotaRow(row, providerKind))
      const resolvedPlanType = planType(quotaRows, identity.plan_type)
      const planDisplay = planDisplayFor(providerKind, resolvedPlanType)
      const priorityLabel = planDisplay.tone === "priority" ? planDisplay.label : undefined
      const passiveQuota = passiveAccountObservation(providerKind, identity.passive_quota)
      const passiveModelQuotas = passiveModelObservations(providerKind, identity.passive_model_quotas)

      let status: LiveCapacityStatus = observation ? "observed" : "no_observation"
      let error: string | undefined
      let errorLabel: string | undefined
      if (!supported) {
        status = "unsupported"
      } else if (taskState?.status === "starting" || taskState?.status === "queued" || taskState?.status === "running") {
        status = "refreshing"
      } else if (taskState?.status === "failed") {
        status = "failed"
        errorLabel = rejectionLabel(taskState.error)
        error = taskState.error
      }

      const row: LiveCapacityRow = {
        id: identity.id,
        authIndex: identity.identity,
        provider: identity.provider,
        providerKind,
        providerLabel: providerLabelFor(providerKind, identity),
        type: identity.type,
        name: identity.name,
        alias: identity.alias,
        displayName: identity.displayName,
        disabled: identity.disabled === true,
        unavailable: identity.unavailable ?? null,
        accountState: accountStateFromIdentity(identity.status),
        status,
        refreshPhase: taskState?.status === "starting" || taskState?.status === "queued" || taskState?.status === "running" ? taskState.status : undefined,
        errorLabel,
        error,
        fiveHour: fiveHour ? metricFromQuotaRow(fiveHour, providerKind) : undefined,
        weekly: weekly ? metricFromQuotaRow(weekly, providerKind) : undefined,
        additionalMetrics,
        planType: resolvedPlanType,
        planLabel: planDisplay.label,
        planTone: planDisplay.tone,
        priorityLabel,
        isPriorityAccount: Boolean(priorityLabel),
        isConstrained: providerKind !== "codex" && quotaRows.some(isConstrainedQuotaRow),
        observedAt: observation?.observedAt,
        metadataObservedAt: identity.metadata_observed_at,
        lastRefresh: identity.last_refresh,
        nextRetryAfter: identity.next_retry_after,
        authRenewal: identity.auth_renewal,
        credentialError: identity.credential_error ?? null,
        passiveQuota,
        passiveModelQuotas,
        // active_start only carries signal while still in the future (the
        // subscription is not yet effective); past starts are display noise.
        activeStart: isFutureTimestamp(identity.active_start) ? identity.active_start : null,
        // Same rule for active_until: past ends are almost always stale
        // id_token metadata, not real expiries.
        activeUntil: isFutureTimestamp(identity.active_until) ? identity.active_until : null,
      }
      if (providerKind === "codex") {
        // Paid credits extend usage; an empty balance does not exhaust the
        // included allowance. Account attention follows the displayed quotas.
        row.isConstrained = mergeCapacityEntries(row).some(({ metric }) => !metric.credit && metric.tone === "red")
      }
      return row
    })
    .sort(compareLiveCapacityRows)
}

function passiveAccountObservation(providerKind: ProviderKind, observation: PassiveQuotaObservation | null | undefined): LiveCapacityPassiveObservation | undefined {
  if (!supportsPassiveQuota(providerKind) || observation?.source !== "cpa_passive" || observation.scope !== "account" || !validObservationTime(observation.observed_at)) {
    return undefined
  }
  const metrics = observation.quota.map((row) => metricFromQuotaRow(row, providerKind))
  if (metrics.length === 0 && !observation.active_limit) return undefined
  return { source: observation.source, observedAt: observation.observed_at, activeLimit: observation.active_limit, metrics }
}

function passiveModelObservations(providerKind: ProviderKind, observations: PassiveModelQuotaObservation[] | null | undefined): LiveCapacityPassiveModelObservation[] {
  if (!supportsPassiveQuota(providerKind)) return []
  return (observations ?? []).flatMap((observation) => {
    const model = observation.model.trim()
    if (observation.source !== "cpa_passive" || observation.scope !== "model" || !model || !validObservationTime(observation.observed_at)) return []
    const metrics = observation.quota.map((row) => metricFromQuotaRow(row, providerKind))
    if (metrics.length === 0 && !observation.active_limit) return []
    return [{ source: observation.source, model, observedAt: observation.observed_at, activeLimit: observation.active_limit, metrics }]
  })
}

function supportsPassiveQuota(providerKind: ProviderKind): boolean {
  return providerKind === "claude" || providerKind === "codex"
}

function validObservationTime(value: string): boolean {
  return value.trim() !== "" && parseTime(value) !== undefined
}

export function accountStateFromIdentity(status: KeyIdentity["status"]): LiveCapacityAccountState {
  switch (status) {
    case "active":
      return { kind: status, label: "Active", explanation: "Active in CPA.", tone: "green" }
    case "pending":
      return { kind: status, label: "Pending", explanation: "Waiting on an external action.", tone: "amber" }
    case "refreshing":
      return { kind: status, label: "Refreshing", explanation: "Refreshing credentials.", tone: "amber" }
    case "error":
      return { kind: status, label: "Error", explanation: "CPA error.", tone: "red" }
    case "disabled":
      return { kind: status, label: "Disabled", explanation: "Disabled in CPA.", tone: "amber" }
    case "unknown":
      return { kind: status, label: "Unknown", explanation: "Unknown in CPA.", tone: "muted" }
    case "other":
      return { kind: status, label: "Other state", explanation: "Other CPA state.", tone: "muted" }
    default:
      return { kind: "not_reported", label: "No state", explanation: "CPA did not report a state.", tone: "muted" }
  }
}

function isFutureTimestamp(value: string | null | undefined): boolean {
  const time = parseTime(value)
  return time !== undefined && time > Date.now()
}

export function mergeCapacityEntries(row: LiveCapacityRow): CapacityEntry[] {
  const candidates: CapacityEntry[] = []
  for (const metric of [row.fiveHour, row.weekly, ...row.additionalMetrics]) {
    if (metric) candidates.push(capacityEntry(metric, "probe", row.observedAt))
  }
  const manualTime = parseTime(row.observedAt)
  const passiveTime = parseTime(row.passiveQuota?.observedAt)
  // A successful Codex probe reports the complete current account inventory.
  // Older passive rows cannot restore allowances absent from that response.
  const usePassive = row.providerKind !== "codex" || manualTime === undefined || (passiveTime !== undefined && passiveTime > manualTime)
  if (usePassive) {
    for (const metric of row.passiveQuota?.metrics ?? []) {
      candidates.push(capacityEntry(metric, "reported", row.passiveQuota?.observedAt))
    }
  }

  const entries: CapacityEntry[] = []
  const mergeIndexByKey = new Map<string, number>()
  for (const entry of candidates) {
    const key = capacityMergeKey(entry)
    if (key === null) {
      entries.push(entry)
      continue
    }
    const existingIndex = mergeIndexByKey.get(key)
    if (existingIndex === undefined) {
      mergeIndexByKey.set(key, entries.length)
      entries.push(entry)
      continue
    }
    // Probe candidates iterate first, so keeping the incumbent on equal
    // observation times is what prefers probe over reported.
    const existingTime = parseTime(entries[existingIndex].observedAt) ?? Number.NEGATIVE_INFINITY
    const candidateTime = parseTime(entry.observedAt) ?? Number.NEGATIVE_INFINITY
    if (candidateTime > existingTime) entries[existingIndex] = entry
  }
  return entries
}

export interface CapacityLayout {
  /** True only for providers whose cards render fixed 5h/Weekly slots. */
  hasWindowSkeleton: boolean
  baseShort?: CapacityEntry
  baseLong?: CapacityEntry
  /** Explicit Codex Reserve readings rendered in the main card area. */
  reserve: CapacityEntry[]
  /** Surface rows for providers without a window skeleton. */
  main: CapacityEntry[]
  /** Folded rows: named limits, unknown-window base rows, and window-less pass-throughs. */
  extras: CapacityEntry[]
  credits: CapacityEntry[]
}

export function capacityLayout(entries: CapacityEntry[], providerKind: ProviderKind): CapacityLayout {
  const credits = entries.filter((entry) => entry.metric.credit)
  entries = entries.filter((entry) => !entry.metric.credit)
  if (providerKind === "claude") {
    const layout: CapacityLayout = { hasWindowSkeleton: true, main: [], extras: [], reserve: [], credits }
    for (const entry of entries) {
      if (entry.isBaseWindow && entry.windowRole === "short") layout.baseShort = entry
      else if (entry.isBaseWindow && entry.windowRole === "long") layout.baseLong = entry
      else layout.extras.push(entry)
    }
    return layout
  }
  if (providerKind === "codex") {
    const layout: CapacityLayout = { hasWindowSkeleton: false, main: [], extras: [], reserve: [], credits }
    for (const entry of entries) {
      if (entry.metric.isLunaReserve) layout.reserve.push(entry)
      else if (entry.isBaseWindow && (entry.windowRole === "short" || entry.windowRole === "long")) layout.main.push(entry)
      else layout.extras.push(entry)
    }
    layout.main.sort((a, b) => Number(a.windowRole === "long") - Number(b.windowRole === "long"))
    return layout
  }
  return {
    hasWindowSkeleton: false,
    main: entries.filter((entry) => entry.isBaseWindow || entry.windowRole === null),
    extras: entries.filter((entry) => !entry.isBaseWindow && entry.windowRole !== null),
    reserve: [],
    credits,
  }
}

function capacityEntry(metric: LiveCapacityMetric, source: CapacityEntry["source"], observedAt?: string): CapacityEntry {
  const windowRole = capacityWindowRole(metric)
  return {
    metric,
    source,
    observedAt,
    windowRole,
    isBaseWindow: capacityLabelStem(metric.label) === "base",
  }
}

function capacityMergeKey(entry: CapacityEntry): string | null {
  if (entry.metric.credit) return "codex.credits"
  if (entry.windowRole === null) return null
  return `${capacityLabelStem(entry.metric.label)}|${entry.windowRole}`
}

const WINDOW_LABEL_SUFFIX = /\s+(5h|weekly|window)$/i

function capacityLabelStem(label: string): string {
  const normalized = label.trim().toLowerCase()
  if (normalized === "5h" || normalized === "weekly" || normalized === "window") return "base"
  return normalized.replace(WINDOW_LABEL_SUFFIX, "")
}

function capacityWindowRole(metric: LiveCapacityMetric): CapacityWindowRole | null {
  if (metric.windowSeconds === FIVE_HOUR_WINDOW_SECONDS) return "short"
  if (metric.windowSeconds === WEEKLY_WINDOW_SECONDS) return "long"
  const label = metric.label.trim().toLowerCase()
  if (label.includes("5h")) return "short"
  if (label.includes("weekly")) return "long"
  if (metric.windowSeconds !== undefined) return "unknown"
  if (label === "window" || label.endsWith(" window")) return "unknown"
  return null
}

export function mergeLiveCapacityRowOrder(currentOrder: string[], rows: LiveCapacityRow[]): string[] {
  const rowAuthIndexes = new Set(rows.map((row) => row.authIndex))
  const nextOrder = currentOrder.filter((authIndex) => rowAuthIndexes.has(authIndex))
  const orderedAuthIndexes = new Set(nextOrder)
  for (const row of rows) {
    if (!orderedAuthIndexes.has(row.authIndex)) {
      nextOrder.push(row.authIndex)
    }
  }
  if (nextOrder.length === currentOrder.length && nextOrder.every((authIndex, index) => authIndex === currentOrder[index])) {
    return currentOrder
  }
  return nextOrder
}

export function orderLiveCapacityRows(rows: LiveCapacityRow[], rowOrder: string[]): LiveCapacityRow[] {
  if (rowOrder.length === 0) return rows
  const orderByAuthIndex = new Map(rowOrder.map((authIndex, index) => [authIndex, index]))
  return [...rows].sort((a, b) => {
    const aOrder = orderByAuthIndex.get(a.authIndex)
    const bOrder = orderByAuthIndex.get(b.authIndex)
    if (aOrder !== undefined && bOrder !== undefined) return aOrder - bOrder
    if (aOrder !== undefined) return -1
    if (bOrder !== undefined) return 1
    return 0
  })
}

export function isSupportedQuotaIdentity(identity: KeyIdentity): boolean {
  return providerKindFromIdentity(identity) !== "unsupported"
}

export function providerKindFromIdentity(identity: Pick<KeyIdentity, "provider" | "type">): ProviderKind {
  return [identity.provider, identity.type]
    .map(normalizeProviderValue)
    .map((value) => PROVIDER_KIND_ALIASES[value])
    .find((kind): kind is ProviderKind => Boolean(kind)) ?? "unsupported"
}

function normalizeProviderValue(value: string): string {
  return value.trim().toLowerCase()
}

function providerLabelFor(providerKind: ProviderKind, identity: Pick<KeyIdentity, "provider" | "type">): string {
  if (providerKind !== "unsupported") return PROVIDER_KIND_LABELS[providerKind]
  return identity.provider.trim() || identity.type.trim() || PROVIDER_KIND_LABELS.unsupported
}

function priorityLabelFor(providerKind: ProviderKind, planTypeValue: string): string | undefined {
  if (providerKind === "codex" && hasPlanTypeValue(planTypeValue, "pro")) return "Pro"
  if (providerKind === "claude" && hasPlanTypeValue(planTypeValue, "max")) return "Max"
  return undefined
}

function planDisplayFor(providerKind: ProviderKind, planTypeValue: string): { label?: string; tone: LiveCapacityPlanTone } {
  const normalizedPlanType = planTypeValue.trim()
  if (!normalizedPlanType) return { tone: "none" }
  const priorityLabel = priorityLabelFor(providerKind, normalizedPlanType)
  if (priorityLabel) return { label: priorityLabel, tone: "priority" }
  return { label: formatPlanType(normalizedPlanType), tone: "ordinary" }
}

function formatPlanType(planTypeValue: string): string {
  return planTypeValue
    .split(/[\s_-]+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(" ")
}

export const FIVE_HOUR_WINDOW_SECONDS = 18_000
export const WEEKLY_WINDOW_SECONDS = 604_800

function findQuotaWindow(rows: QuotaRow[], kind: "5h" | "weekly"): QuotaRow | undefined {
  const seconds = kind === "5h" ? FIVE_HOUR_WINDOW_SECONDS : WEEKLY_WINDOW_SECONDS
  const rateLimitWindows = rows.filter(isRateLimitWindow)
  const meters = rateLimitWindows.length > 0 ? rateLimitWindows : rows.filter(canOccupySharedWindowMeter)
  // Among rate_limit windows, window.seconds distinguishes 5h vs Weekly.
  // Label matching covers providers that omit window.seconds entirely.
  return (
    meters.find((row) => row.window?.seconds === seconds) ??
    meters.find((row) => matchesWindowKindLabel(row, kind))
  )
}

function isRateLimitWindow(row: QuotaRow): boolean {
  const key = row.key ?? ""
  return key.startsWith("rate_limit.") || key.startsWith("codex.rate_limit.")
}

function canOccupySharedWindowMeter(row: QuotaRow): boolean {
  const key = row.key ?? ""
  if (isRateLimitWindow(row)) return true
  if (row.scope === "additional" || key.startsWith("additional_rate_limits.")) return false
  if (key.startsWith("code_review_rate_limit.")) return false
  if (key.startsWith("codex.") && !key.startsWith("codex.rate_limit.")) return false
  return true
}

function matchesWindowKindLabel(row: QuotaRow, kind: "5h" | "weekly"): boolean {
  const label = (row.label ?? "").toLowerCase()
  if (kind === "5h") return label === "5h" || label.includes("5h")
  return label === "weekly" || label.includes("weekly") || label.includes("7d")
}

const WINDOW_UNIT_SECONDS: Record<string, number> = {
  second: 1,
  minute: 60,
  hour: 3_600,
  day: 86_400,
  week: 604_800,
}

/** Codex reports window.seconds directly; Kimi reports duration+unit. */
function quotaWindowSeconds(window: QuotaWindow | undefined): number | undefined {
  if (!window) return undefined
  if (typeof window.seconds === "number" && window.seconds > 0) return window.seconds
  if (typeof window.duration === "number" && window.duration > 0 && window.unit) {
    const unit = window.unit.trim().toLowerCase().replace(/s$/, "")
    const unitSeconds = WINDOW_UNIT_SECONDS[unit]
    if (unitSeconds) return window.duration * unitSeconds
  }
  return undefined
}

function metricFromQuotaRow(row: QuotaRow, providerKind: ProviderKind): LiveCapacityMetric {
  const credit = isCreditBalanceRow(row)
  const progress = credit ? null : progressFromQuotaRow(row)
  const label = metricLabel(row)
  // Only the explicitly named reserve limit earns the product label. A request
  // model or the metered feature alone does not establish an allowance's identity.
  const isLunaReserve = providerKind === "codex" && isGptReserveIdentity(row)
  return {
    label,
    ...(isLunaReserve ? {
      displayLabel: lunaReserveDisplayLabel(label),
      description: "gpt-reserve · Extra Luna usage after regular usage is exhausted.",
      isLunaReserve: true,
    } : {}),
    ...(credit ? { credit: {
      balance: row.balance !== undefined ? formatCreditBalance(row.balance) : typeof row.remaining === "number" ? formatCreditBalance(String(row.remaining)) : undefined,
      hasCredits: row.hasCredits,
      unlimited: row.unlimited,
      overageLimitReached: row.overageLimitReached,
      allowed: row.allowed,
      limitReached: row.limitReached,
    } } : {}),
    valueLabel: valueLabel(row),
    resetAt: row.resetAt,
    resetAfterSeconds: typeof row.resetAfterSeconds === "number" ? row.resetAfterSeconds : undefined,
    progress,
    tone: credit ? "muted" : toneFromProgress(row, progress),
    windowSeconds: quotaWindowSeconds(row.window),
  }
}

function isGptReserveIdentity(row: QuotaRow): boolean {
  if (row.metric?.trim() === "gpt-reserve") return true
  return codexLimitNameFromKey(row.key) === "gpt-reserve"
}

function codexLimitNameFromKey(key: string | undefined): string | undefined {
  if (!key) return undefined
  const additional = /^additional_rate_limits\.([^.]*)/.exec(key)
  if (additional) return additional[1]
  const passive = /^codex\.([^.]+)/.exec(key)
  if (!passive) return undefined
  return passive[1].replace(/^additional-/, "")
}

function lunaReserveDisplayLabel(label: string): string {
  const match = label.match(/\s+(5h|Weekly|Window)$/i)
  return match ? `Luna Reserve ${match[1]}` : "Luna Reserve"
}

function metricLabel(row: QuotaRow): string {
  return row.label || row.metric || row.scope || row.key || "Capacity"
}

function progressFromQuotaRow(row: QuotaRow): number | null {
  if (typeof row.usedPercent === "number") {
    return clamp(row.usedPercent)
  }
  if (typeof row.remainingFraction === "number") {
    return clamp((1 - row.remainingFraction) * 100)
  }
  if (typeof row.used === "number" && typeof row.limit === "number" && row.limit > 0) {
    return clamp((row.used / row.limit) * 100)
  }
  if (typeof row.remaining === "number" && typeof row.limit === "number" && row.limit > 0) {
    return clamp((1 - row.remaining / row.limit) * 100)
  }
  return null
}

function valueLabel(row: QuotaRow): string {
  if (isCreditBalanceRow(row)) return creditValueLabel(row)

  let measurement = ""
  if (row.unlimited === true) measurement = "Unlimited"
  else if (typeof row.usedPercent === "number") measurement = `${Math.round(row.usedPercent)}% used`
  else if (typeof row.remainingFraction === "number") measurement = `${Math.round((1 - row.remainingFraction) * 100)}% used`
  if (typeof row.remaining === "number" && typeof row.limit === "number" && row.limit > 0) {
    measurement ||= `${formatQuotaNumber(Math.max(0, row.limit - row.remaining))} / ${formatQuotaNumber(row.limit)} used`
  }
  if (!measurement && typeof row.remaining === "number") measurement = `${formatQuotaNumber(row.remaining)}${row.unit ? ` ${row.unit}` : ""} left`
  if (!measurement && typeof row.used === "number" && typeof row.limit === "number") measurement = `${formatQuotaNumber(row.used)} / ${formatQuotaNumber(row.limit)} used`

  let state = ""
  if (row.allowed === false) state = "Blocked"
  else if (row.limitReached === true) state = "Limit reached"

  if (measurement && state) return `${measurement} · ${state}`
  return measurement || state || "Measured"
}

function isCreditBalanceRow(row: QuotaRow): boolean {
  return row.metric === "credits" || row.key === "credits" || row.key === "codex.credits" || row.unit === "credits"
}

function creditValueLabel(row: QuotaRow): string {
  const facts: string[] = []
  if (row.balance !== undefined) facts.push(`${formatCreditBalance(row.balance)} credits left`)
  else if (typeof row.remaining === "number") facts.push(`${formatCreditBalance(String(row.remaining))} credits left`)
  if (typeof row.hasCredits === "boolean") facts.push(row.hasCredits ? "Credits available" : "No credits")
  if (row.unlimited === true) facts.push("Unlimited")
  if (row.overageLimitReached === true) facts.push("Overage limit reached")
  if (row.allowed === false) facts.push("Blocked")
  else if (row.limitReached === true) facts.push("Limit reached")
  return facts.join(" · ") || "Measured"
}

function formatCreditBalance(balance: string): string {
  // Keep the backend's exact decimal value: Number/Intl would round long balances.
  const [integer, fraction] = balance.split(".")
  const grouped = integer.replace(/\B(?=(\d{3})+(?!\d))/g, ",")
  const significantFraction = fraction?.replace(/0+$/, "")
  return significantFraction ? `${grouped}.${significantFraction}` : grouped
}

function toneFromProgress(row: QuotaRow, progress: number | null): LiveCapacityMetric["tone"] {
  if (row.limitReached || row.allowed === false) return "red"
  if (isRemainingExhausted(row)) return "red"
  if (progress === null) return "muted"
  if (progress >= 100) return "red"
  if (progress >= 80) return "amber"
  return "green"
}

function isConstrainedQuotaRow(row: QuotaRow | undefined): boolean {
  if (!row || isCreditBalanceRow(row)) return false
  if (row.limitReached || row.allowed === false) return true
  if (isRemainingExhausted(row)) return true
  const progress = progressFromQuotaRow(row)
  return !isCreditBalanceRow(row) && progress !== null && progress >= 100
}

function isRemainingExhausted(row: QuotaRow): boolean {
  if (row.balance !== undefined) return row.unlimited !== true && /^0+(?:\.0+)?$/.test(row.balance)
  return row.unlimited !== true && typeof row.remaining === "number" && row.remaining <= 0
}

export interface LiveCapacityResetCountdown {
  /** Compact relative label, e.g. "2h 13m". */
  relativeLabel: string
  /** True once the reset instant has passed. */
  isDue: boolean
  /** Absolute reset instant (ISO), when it could be derived. */
  resetAt?: string
}

/**
 * Resolves a metric's reset hint to a countdown. resetAt is absolute;
 * resetAfterSeconds is anchored to the observation time, never to now.
 * Returns undefined when no usable reset hint exists (rendered as "-").
 */
export function resetCountdown(
  metric: Pick<LiveCapacityMetric, "resetAt" | "resetAfterSeconds">,
  observedAt?: string,
  now: number = Date.now(),
): LiveCapacityResetCountdown | undefined {
  let instant = parseTime(metric.resetAt)
  if (instant === undefined && typeof metric.resetAfterSeconds === "number") {
    const anchor = parseTime(observedAt)
    if (anchor !== undefined) instant = anchor + metric.resetAfterSeconds * 1000
  }
  if (instant === undefined) return undefined
  const seconds = Math.round((instant - now) / 1000)
  return {
    relativeLabel: seconds <= 0 ? "due" : formatCountdownDuration(seconds),
    isDue: seconds <= 0,
    resetAt: new Date(instant).toISOString(),
  }
}

function parseTime(value: string | null | undefined): number | undefined {
  if (!value) return undefined
  const time = new Date(value).getTime()
  return Number.isFinite(time) ? time : undefined
}

function formatCountdownDuration(seconds: number): string {
  if (seconds < 60) return `${seconds}s`
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return `${minutes}m`
  const hours = Math.floor(minutes / 60)
  if (hours < 48) return `${hours}h ${minutes % 60}m`
  const days = Math.floor(hours / 24)
  return `${days}d ${hours % 24}h`
}

function planType(rows: QuotaRow[], identityPlanType?: string | null): string {
  const quotaPlanType = rows.find((row) => row.planType)?.planType?.trim()
  if (quotaPlanType) return quotaPlanType
  return identityPlanType?.trim() ?? ""
}

function rejectionLabel(code: string): string {
  switch (code) {
    case "refresh_unavailable":
      return "Refresh unavailable"
    case "unsupported":
      return "Unsupported"
    case "not_auth_file":
      return "Not auth-file"
    case "not_found":
      return "Not found"
    case "duplicate":
      return "Already refreshing"
    case "invalid":
      return "Invalid"
    default:
      return code || "Failed"
  }
}

function compareLiveCapacityRows(a: LiveCapacityRow, b: LiveCapacityRow): number {
  const priority = rowPriority(a) - rowPriority(b)
  if (priority !== 0) return priority
  return `${accountTitle(a)} ${a.authIndex}`.localeCompare(`${accountTitle(b)} ${b.authIndex}`)
}

function rowPriority(row: LiveCapacityRow): number {
  if (row.status === "unsupported") return 4
  if (row.providerKind === "codex" && row.priorityLabel === "Pro") return 0
  if (row.providerKind === "claude" && row.priorityLabel === "Max") return 1
  if (row.providerKind === "codex" || row.providerKind === "claude") return 2
  return 3
}

function accountTitle(row: LiveCapacityRow): string {
  return row.alias || row.displayName || row.name || row.authIndex
}

function hasPlanTypeValue(planTypeValue: string, keyword: string): boolean {
  return planTypeValue.toLowerCase().includes(keyword)
}

function clamp(value: number): number {
  return Math.max(0, Math.min(100, value))
}

function formatQuotaNumber(value: number): string {
  return Intl.NumberFormat("en", { maximumFractionDigits: value >= 10 ? 0 : 1 }).format(value)
}
