import type { KeyboardEvent, ReactNode } from "react"
import type { LucideIcon } from "lucide-react"
import { cn } from "@/lib/utils"

export interface TabBarItem<T extends string> {
  value: T
  label: ReactNode
  icon?: LucideIcon
  /** Muted trailing text such as the tab's time scope. */
  hint?: ReactNode
  /** Small trailing count that needs attention, e.g. missing cost rates; omit when zero. */
  badge?: ReactNode
}

export interface TabBarProps<T extends string> {
  items: TabBarItem<T>[]
  active: T
  onSelect: (value: T) => void
  label: string
  /** Prefix for tab and panel ids: tabs get `${idPrefix}-tab-${value}`, the panel `${idPrefix}-panel`. */
  idPrefix: string
  className?: string
}

/** Segmented WAI-ARIA tab list: arrow keys, Home and End move focus and selection together. */
export function TabBar<T extends string>({ items, active, onSelect, label, idPrefix, className }: TabBarProps<T>) {
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const index = items.findIndex((item) => item.value === active)
    const nextIndex =
      event.key === "ArrowRight" ? (index + 1) % items.length
      : event.key === "ArrowLeft" ? (index - 1 + items.length) % items.length
      : event.key === "Home" ? 0
      : event.key === "End" ? items.length - 1
      : -1
    if (nextIndex < 0) return
    event.preventDefault()
    const next = items[nextIndex].value
    onSelect(next)
    document.getElementById(`${idPrefix}-tab-${next}`)?.focus()
  }

  return (
    <div
      role="tablist"
      aria-label={label}
      onKeyDown={onKeyDown}
      className={cn("flex max-w-full items-center overflow-x-auto rounded-lg border border-border bg-card p-1", className)}
    >
      {items.map((item) => {
        const selected = item.value === active
        const Icon = item.icon
        return (
          <button
            key={item.value}
            type="button"
            role="tab"
            id={`${idPrefix}-tab-${item.value}`}
            aria-selected={selected}
            aria-controls={`${idPrefix}-panel`}
            tabIndex={selected ? 0 : -1}
            onClick={() => onSelect(item.value)}
            className={cn(
              "flex shrink-0 items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
              selected ? "bg-foreground text-background" : "text-muted-foreground hover:bg-muted hover:text-foreground",
            )}
          >
            {Icon ? <Icon className="h-3.5 w-3.5" aria-hidden="true" /> : null}
            {item.label}
            {item.hint ? <span className="text-[10px] opacity-60">{item.hint}</span> : null}
            {item.badge !== undefined && item.badge !== null ? (
              <span
                className={cn(
                  "rounded-full px-1.5 text-[11px] tabular-nums",
                  selected ? "bg-background/20 text-background" : "bg-amber-500/15 text-amber-700 dark:text-amber-300",
                )}
              >
                {item.badge}
              </span>
            ) : null}
          </button>
        )
      })}
    </div>
  )
}
