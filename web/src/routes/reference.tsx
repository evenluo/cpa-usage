import { createFileRoute } from "@tanstack/react-router"
import { normalizeReferenceSearch } from "@/features/reference-data/reference-tabs"

export const Route = createFileRoute("/reference")({
  validateSearch: normalizeReferenceSearch,
})
