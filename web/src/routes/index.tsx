import { createFileRoute } from "@tanstack/react-router"
import { normalizeDashboardSearch } from "@/features/usage-intelligence/dashboard-tabs"

export const Route = createFileRoute("/")({
  validateSearch: normalizeDashboardSearch,
})
