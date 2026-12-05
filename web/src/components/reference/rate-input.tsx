export interface RateInputProps {
  label: string
  /** Accessible name when the visible label is ambiguous on its own (e.g. inside a tier group). */
  ariaLabel?: string
  value: string
  onChange: (value: string) => void
  placeholder?: string
  title?: string
}

export function RateInput({ label, ariaLabel, value, onChange, placeholder = "-", title }: RateInputProps) {
  return (
    <label title={title} className="block">
      <span className="text-xs font-medium text-muted-foreground">{label}</span>
      <input
        type="number"
        inputMode="decimal"
        min="0"
        step="any"
        aria-label={ariaLabel}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={placeholder}
        className="mt-1 h-9 w-full rounded-md border border-input bg-background px-3 text-sm tabular-nums outline-hidden focus-visible:ring-1 focus-visible:ring-terracotta-500"
      />
    </label>
  )
}
