import type { KeyboardEvent, ReactNode } from "react"
import { cn } from "@/lib/utils"

export interface TabBarItem<T extends string> {
  value: T
  label: ReactNode
  /** Small trailing count of open to-dos in that tab; omit when there are none. */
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
              "flex shrink-0 items-center gap-1.5 rounded-md px-3 py-1.5 text-sm font-medium transition-colors",
              selected ? "bg-terracotta-500 text-white" : "text-muted-foreground hover:bg-muted hover:text-foreground",
            )}
          >
            {item.label}
            {item.badge !== undefined && item.badge !== null ? (
              <span
                className={cn(
                  "rounded-full px-1.5 text-[11px] tabular-nums",
                  selected ? "bg-white/20 text-white" : "bg-amber-500/15 text-amber-700 dark:text-amber-300",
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
