export interface RateInputProps {
  label: string
  value: string
  onChange: (value: string) => void
  placeholder?: string
  title?: string
}

export function RateInput({
  label,
  value,
  onChange,
  placeholder = "-",
  title,
}: RateInputProps) {
  return (
    <label title={title}>
      <span className="text-[10px] font-medium text-muted-foreground">{label}</span>
      <input
        type="number"
        min="0"
        step="0.000001"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={placeholder}
        className="mt-1 h-9 w-full rounded-md border border-input bg-background px-3 text-sm outline-hidden focus-visible:ring-1 focus-visible:ring-terracotta-500"
      />
    </label>
  )
}
