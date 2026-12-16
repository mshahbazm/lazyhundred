/**
 * Choosing from a long list by typing: several as chips in the field (`PickMany`), or one
 * (`PickOne`). For lists too long to scan (countries, languages); a short list stays checkboxes
 * or a plain select.
 */
import { useMemo, type ReactNode } from 'react'
import {
  Combobox,
  ComboboxChip,
  ComboboxChips,
  ComboboxChipsInput,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
  ComboboxTrigger,
  ComboboxValue,
  useComboboxAnchor,
} from '@/components/ui/combobox'
import { InputGroupAddon } from '@/components/ui/input-group'
import { useT } from '@/i18n'
import { cn } from '@/lib/cn'

/**
/** A choice; `icon` is a small picture before its name (a country's flag). */
export type PickOption = { value: string; label: string; icon?: ReactNode }

const same = (a: PickOption, b: PickOption) => a.value === b.value
/** A picked value as its option; one the list doesn't have still shows, by its code. */
const optionOf = (options: readonly PickOption[], value: string): PickOption =>
  options.find((o) => o.value === value) ?? { value, label: value }

function Options() {
  const t = useT().common
  return (
    <>
      <ComboboxEmpty>{t.nothingFound}</ComboboxEmpty>
      <ComboboxList>
        {(o: PickOption) => (
          <ComboboxItem key={o.value} value={o}>
            {o.icon}
            <span className="min-w-0 flex-1 truncate">{o.label}</span>
          </ComboboxItem>
        )}
      </ComboboxList>
    </>
  )
}

/** Several from a long list: each picked one is a chip in the field, typing narrows the list. */
export function PickMany({
  id,
  label,
  options,
  value,
  onChange,
  placeholder,
  className,
  compact,
}: {
  /** Summarize selections when the removable chips are shown outside this input. */
  compact?: boolean
  id?: string
  /** What is being picked, for screen readers. */
  label: string
  options: readonly PickOption[]
  value: readonly string[]
  onChange: (next: string[]) => void
  placeholder?: string
  className?: string
}) {
  const t = useT().common
  const anchor = useComboboxAnchor()
  const picked = useMemo(() => value.map((v) => optionOf(options, v)), [value, options])
  const summary = compact && picked.length ? picked.map((o) => o.label).join(', ') : undefined
  return (
    <Combobox
      multiple
      autoHighlight
      items={options}
      value={picked}
      onValueChange={(next: PickOption[]) => onChange(next.map((o) => o.value))}
      isItemEqualToValue={same}
    >
      <ComboboxChips ref={anchor} className={cn('w-full', className)}>
        <ComboboxValue>
          {(chosen: PickOption[]) => (
            <>
              {!compact && chosen.map((o) => <ComboboxChip key={o.value}>{o.label}</ComboboxChip>)}
              <ComboboxChipsInput
                id={id}
                aria-label={label}
                className={compact ? 'min-w-0 truncate placeholder:text-foreground' : undefined}
                placeholder={chosen.length ? summary : (placeholder ?? t.typeToSearch)}
              />
              {compact && <ComboboxTrigger aria-label={t.showOptions} className="shrink-0" />}
            </>
          )}
        </ComboboxValue>
      </ComboboxChips>
      <ComboboxContent anchor={anchor} className={compact ? 'data-[chips=true]:min-w-56' : undefined}>
        <Options />
      </ComboboxContent>
    </Combobox>
  )
}

/** One from a long list, found by typing. `clearable` lets it go back to nothing picked. */
export function PickOne({
  id,
  label,
  options,
  value,
  onChange,
  placeholder,
  className,
  clearable = true,
}: {
  id?: string
  label?: string
  options: readonly PickOption[]
  value: string | undefined
  onChange: (next: string | undefined) => void
  placeholder?: string
  className?: string
  clearable?: boolean
}) {
  const t = useT().common
  const picked = useMemo(() => (value ? optionOf(options, value) : null), [value, options])
  return (
    <Combobox
      autoHighlight
      items={options}
      value={picked}
      onValueChange={(next: PickOption | null) => (next || clearable) && onChange(next?.value)}
      isItemEqualToValue={same}
    >
      {/* Focus selects what is there, so typing starts a new search. */}
      <ComboboxInput
        id={id}
        aria-label={label}
        placeholder={placeholder ?? t.typeToSearch}
        showClear={clearable && !!picked}
        className={cn('w-full', className)}
        onFocus={(e) => e.currentTarget.select()}
      >
        {picked?.icon && <InputGroupAddon align="inline-start">{picked.icon}</InputGroupAddon>}
      </ComboboxInput>
      <ComboboxContent>
        <Options />
      </ComboboxContent>
    </Combobox>
  )
}
