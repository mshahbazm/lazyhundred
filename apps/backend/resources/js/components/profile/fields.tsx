/** Form pieces the profile is built from: a labelled field, a few-choices select, tags, and lists of lines. */
import { PlusIcon, XIcon } from 'lucide-react'
import { useId, useState, type ReactNode } from 'react'
import { PickOne, type PickOption } from '@/components/app/pick'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/cn'

/** A label above its control, with an optional line of help under it. */
export function Field({
  label,
  hint,
  className,
  children,
}: {
  label: ReactNode
  hint?: ReactNode
  className?: string
  children: (id: string) => ReactNode
}) {
  const id = useId()
  return (
    <div className={cn('grid content-start gap-2', className)}>
      <Label htmlFor={id}>{label}</Label>
      {children(id)}
      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  )
}

/** A one-line text field. */
export function TextField({
  label,
  value,
  onChange,
  hint,
  placeholder,
  type = 'text',
  className,
  autoFocus,
}: {
  label: ReactNode
  value: string | undefined
  onChange: (value: string) => void
  hint?: ReactNode
  placeholder?: string
  type?: 'text' | 'email' | 'tel' | 'url'
  className?: string
  autoFocus?: boolean
}) {
  return (
    <Field label={label} hint={hint} className={className}>
      {(id) => (
        <Input
          id={id}
          type={type}
          value={value ?? ''}
          placeholder={placeholder}
          autoFocus={autoFocus}
          onChange={(e) => onChange(e.target.value)}
        />
      )}
    </Field>
  )
}

/** A whole number, or nothing (an empty field clears it). */
export function NumberField({
  label,
  value,
  onChange,
  hint,
  placeholder,
  className,
  min = 0,
  max,
}: {
  label: ReactNode
  value: number | undefined
  onChange: (value: number | undefined) => void
  hint?: ReactNode
  placeholder?: string
  className?: string
  min?: number
  max?: number
}) {
  return (
    <Field label={label} hint={hint} className={className}>
      {(id) => (
        <Input
          id={id}
          type="number"
          inputMode="decimal"
          min={min}
          max={max}
          value={value ?? ''}
          placeholder={placeholder}
          onChange={(e) => {
            const n = e.target.value === '' ? undefined : Number(e.target.value)
            onChange(n === undefined || Number.isNaN(n) ? undefined : n)
          }}
        />
      )}
    </Field>
  )
}

export function TextAreaField({
  label,
  value,
  onChange,
  hint,
  placeholder,
  className,
  rows = 4,
}: {
  label: ReactNode
  value: string | undefined
  onChange: (value: string) => void
  hint?: ReactNode
  placeholder?: string
  className?: string
  rows?: number
}) {
  return (
    <Field label={label} hint={hint} className={className}>
      {(id) => (
        <Textarea
          id={id}
          rows={rows}
          style={{ minHeight: `${rows * 1.5 + 1}rem` }}
          value={value ?? ''}
          placeholder={placeholder}
          onChange={(e) => onChange(e.target.value)}
        />
      )}
    </Field>
  )
}

export type Choice = { value: string; label: string }

/** One of a list of choices. `''` is "nothing picked" and shows the placeholder; `required` can't go back to it. */
export function ChoiceSelect({
  id,
  value,
  onChange,
  choices,
  placeholder,
  className,
  ariaLabel,
  required,
}: {
  id?: string
  value: string
  onChange: (value: string) => void
  choices: Choice[]
  placeholder: string
  className?: string
  ariaLabel?: string
  required?: boolean
}) {
  const items = required ? choices : [{ value: '', label: placeholder }, ...choices]
  return (
    <Select
      items={items}
      value={value || (required ? null : '')}
      onValueChange={(v) => onChange(typeof v === 'string' ? v : '')}
    >
      <SelectTrigger id={id} aria-label={ariaLabel} className={cn('w-full', className)}>
        <SelectValue placeholder={placeholder} />
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false} className="max-h-72">
        {items.map((item) => (
          <SelectItem
            key={item.value}
            value={item.value}
            label={item.label}
            className={item.value === '' ? 'text-muted-foreground' : undefined}
          >
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

export function SelectField({
  label,
  hint,
  className,
  ...select
}: { label: ReactNode; hint?: ReactNode; className?: string } & Omit<Parameters<typeof ChoiceSelect>[0], 'id'>) {
  return (
    <Field label={label} hint={hint} className={className}>
      {(id) => <ChoiceSelect id={id} {...select} />}
    </Field>
  )
}

/** One of a long list (countries), found by typing. `''` is "nothing picked". */
export function PickField({
  label,
  hint,
  className,
  value,
  onChange,
  choices,
  placeholder,
}: {
  label: ReactNode
  hint?: ReactNode
  className?: string
  value: string
  onChange: (value: string) => void
  choices: PickOption[]
  placeholder: string
}) {
  return (
    <Field label={label} hint={hint} className={className}>
      {(id) => (
        <PickOne
          id={id}
          options={choices}
          value={value || undefined}
          onChange={(v) => onChange(v ?? '')}
          placeholder={placeholder}
        />
      )}
    </Field>
  )
}

/** Short items (skills, industries) as removable chips; Enter or a comma adds what's typed. */
export function TagInput({
  id,
  items,
  onChange,
  placeholder,
  removeLabel,
}: {
  id?: string
  items: string[]
  onChange: (items: string[]) => void
  placeholder: string
  removeLabel: (item: string) => string
}) {
  const [text, setText] = useState('')
  const add = (raw: string) => {
    const fresh = raw
      .split(',')
      .map((s) => s.trim())
      .filter((s) => s && !items.some((x) => x.toLowerCase() === s.toLowerCase()))
    if (fresh.length) onChange([...items, ...new Set(fresh)])
    setText('')
  }
  return (
    <div className="flex min-h-9 flex-wrap items-center gap-1.5 rounded-lg border border-input px-1.5 py-1 focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50">
      {items.map((item) => (
        <span key={item} className="inline-flex h-6 items-center gap-0.5 rounded-md bg-tint pr-0.5 pl-2 text-sm">
          {item}
          <button
            type="button"
            aria-label={removeLabel(item)}
            className="grid size-5 place-items-center rounded text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50"
            onClick={() => onChange(items.filter((x) => x !== item))}
          >
            <XIcon className="size-3" />
          </button>
        </span>
      ))}
      <input
        id={id}
        value={text}
        placeholder={placeholder}
        className="h-6 min-w-32 flex-1 bg-transparent px-1 text-sm outline-none placeholder:text-muted-foreground"
        onChange={(e) => (e.target.value.includes(',') ? add(e.target.value) : setText(e.target.value))}
        onBlur={() => text.trim() && add(text)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault()
            add(text)
          } else if (e.key === 'Backspace' && !text && items.length) {
            onChange(items.slice(0, -1))
          }
        }}
      />
    </div>
  )
}

/** Lines of text (highlights, achievements): edit each, remove each, add one more. */
export function LineList({
  items,
  onChange,
  placeholder,
  addLabel,
  removeLabel,
  max,
  multiline,
}: {
  items: string[]
  onChange: (items: string[]) => void
  placeholder?: string
  addLabel: string
  removeLabel: string
  max?: number
  multiline?: boolean
}) {
  const set = (i: number, value: string) => onChange(items.map((x, j) => (j === i ? value : x)))
  // A line just added gets the cursor; lines already there don't steal it on load.
  const [added, setAdded] = useState(false)
  return (
    <div className="grid gap-2">
      {items.map((item, i) => (
        <div key={i} className="flex items-start gap-1.5">
          {multiline ? (
            <Textarea
              rows={1}
              className="min-h-8"
              autoFocus={added && i === items.length - 1}
              value={item}
              placeholder={placeholder}
              aria-label={addLabel}
              onChange={(e) => set(i, e.target.value)}
            />
          ) : (
            <Input
              value={item}
              autoFocus={added && i === items.length - 1}
              placeholder={placeholder}
              aria-label={addLabel}
              onChange={(e) => set(i, e.target.value)}
            />
          )}
          <RemoveButton label={removeLabel} onClick={() => onChange(items.filter((_, j) => j !== i))} />
        </div>
      ))}
      {(max === undefined || items.length < max) && (
        <AddButton
          onClick={() => {
            setAdded(true)
            onChange([...items, ''])
          }}
        >
          {addLabel}
        </AddButton>
      )}
    </div>
  )
}

export function AddButton({ onClick, children }: { onClick: () => void; children: ReactNode }) {
  return (
    <Button type="button" variant="outline" size="sm" className="justify-self-start" onClick={onClick}>
      <PlusIcon />
      {children}
    </Button>
  )
}

export function RemoveButton({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      className="shrink-0 text-muted-foreground hover:text-destructive"
      aria-label={label}
      onClick={onClick}
    >
      <XIcon />
    </Button>
  )
}

/** A checkbox row that reads as one choice: the whole row toggles. */
export function CheckRow({
  checked,
  onChange,
  children,
}: {
  checked: boolean
  onChange: (checked: boolean) => void
  children: ReactNode
}) {
  const id = useId()
  return (
    <label
      className={cn(
        'flex cursor-pointer items-center gap-2.5 rounded-lg border px-3 py-2 text-sm transition-colors select-none has-focus-visible:ring-3 has-focus-visible:ring-ring/50',
        checked ? 'border-brand/40 bg-brand-wash' : 'hover:bg-muted/60',
      )}
    >
      <Checkbox aria-labelledby={id} checked={checked} onCheckedChange={(v) => onChange(v === true)} />
      <span id={id}>{children}</span>
    </label>
  )
}

/** The same choice as a tile: an icon over its name, for a short list picked from at a glance. */
export function CheckTile({
  checked,
  onChange,
  icon,
  children,
}: {
  checked: boolean
  onChange: (checked: boolean) => void
  icon: ReactNode
  children: ReactNode
}) {
  const id = useId()
  return (
    <label
      className={cn(
        'flex cursor-pointer flex-col justify-between gap-2.5 rounded-xl border p-3 text-sm font-medium transition-colors select-none has-focus-visible:ring-3 has-focus-visible:ring-ring/50',
        checked ? 'border-brand bg-brand-wash' : 'hover:border-foreground/25 hover:bg-muted/60',
      )}
    >
      <span className="flex items-start justify-between">
        <span
          className={cn('transition-colors [&>svg]:size-[1.125rem]', checked ? 'text-brand' : 'text-muted-foreground')}
        >
          {icon}
        </span>
        <Checkbox
          aria-labelledby={id}
          checked={checked}
          onCheckedChange={(v) => onChange(v === true)}
          className="rounded-full data-checked:border-brand data-checked:bg-brand"
        />
      </span>
      <span id={id} className="leading-snug text-balance">
        {children}
      </span>
    </label>
  )
}
