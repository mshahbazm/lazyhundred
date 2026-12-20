// The editor's inputs. They look like the text they hold until you point at
// them, so the left side reads like the CV it edits. Styled with the shared
// theme's variables (packages/shared/theme.css), which both apps load, so the
// same classes look right in the dashboard and in the extension's panel.

import { GripVertical, Plus, X } from 'lucide-react'
import {
  type ClipboardEvent,
  type InputHTMLAttributes,
  type KeyboardEvent,
  type ReactNode,
  forwardRef,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'

export const cx = (...c: (string | false | null | undefined)[]) => c.filter(Boolean).join(' ')

const ghost =
  'min-w-0 rounded-md border border-transparent bg-transparent px-1.5 py-1 text-(--foreground) outline-none transition-colors placeholder:text-(--muted-foreground)/60 hover:bg-(--muted) focus:border-(--input) focus:bg-(--background) focus:shadow-[0_0_0_3px_var(--brand-soft)]'

type InputProps = Omit<InputHTMLAttributes<HTMLInputElement>, 'onChange' | 'value'> & {
  value: string
  onChange: (value: string) => void
  /** Sized by its row (a flex item) instead of taking the whole line. */
  inline?: boolean
}

/** A one-line field that reads as text. */
export const Field = forwardRef<HTMLInputElement, InputProps>(function Field({ value, onChange, className, inline, ...rest }, ref) {
  return (
    <input
      ref={ref}
      {...rest}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      className={cx(ghost, inline ? 'w-0' : 'w-full', className)}
    />
  )
})

type TextProps = {
  value: string
  onChange: (value: string) => void
  placeholder?: string
  className?: string
  onKeyDown?: (e: KeyboardEvent<HTMLTextAreaElement>) => void
  onPaste?: (e: ClipboardEvent<HTMLTextAreaElement>) => void
  'aria-label'?: string
}

/** Text that grows with what it holds (Firefox has no field-sizing yet). */
export const Text = forwardRef<HTMLTextAreaElement, TextProps>(function Text({ value, onChange, className, ...rest }, ref) {
  const own = useRef<HTMLTextAreaElement | null>(null)
  const fit = () => {
    const el = own.current
    if (!el) return
    el.style.height = '0px'
    el.style.height = `${el.scrollHeight + 2}px`
  }
  useLayoutEffect(fit, [value])
  useEffect(() => {
    const el = own.current
    if (!el || typeof ResizeObserver === 'undefined') return
    let width = el.clientWidth
    const watch = new ResizeObserver(() => {
      if (el.clientWidth !== width) {
        width = el.clientWidth
        fit()
      }
    })
    watch.observe(el)
    return () => watch.disconnect()
  }, [])
  return (
    <textarea
      {...rest}
      rows={1}
      ref={(el) => {
        own.current = el
        if (typeof ref === 'function') ref(el)
        else if (ref) ref.current = el
      }}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      className={cx(ghost, 'block w-full resize-none overflow-hidden leading-relaxed', className)}
    />
  )
})

/** Pasted CV text: its lines, without the bullet marks people paste along. */
const pastedLines = (text: string) =>
  text.split(/\r?\n/).map((l) => l.replace(/^\s*(?:[•·▪◦‣∙*–—-]|\d+[.)])\s*/, '').trim())

/**
 * Lines as blocks: Enter starts a new line, Backspace at the start joins it to
 * the one above, Alt+↑/↓ or the grip moves it, and pasting several lines makes
 * a line of each.
 */
export function Lines({
  items,
  onChange,
  placeholder,
  addLabel,
  removeLabel,
  dragLabel,
}: {
  items: string[]
  onChange: (items: string[]) => void
  placeholder: string
  addLabel: string
  removeLabel: string
  dragLabel: string
}) {
  const refs = useRef<(HTMLTextAreaElement | null)[]>([])
  const [focus, setFocus] = useState<{ i: number; at: number } | null>(null)
  const [dragging, setDragging] = useState<number | null>(null)
  const [over, setOver] = useState<number | null>(null)

  useEffect(() => {
    if (!focus) return
    const el = refs.current[focus.i]
    if (el) {
      el.focus()
      const at = Math.min(focus.at, el.value.length)
      el.setSelectionRange(at, at)
    }
    setFocus(null)
  }, [focus])

  const move = (from: number, to: number) => {
    if (from === to || to < 0 || to >= items.length) return
    const next = [...items]
    const [line] = next.splice(from, 1)
    next.splice(to, 0, line!)
    onChange(next)
  }

  const keys = (i: number) => (e: KeyboardEvent<HTMLTextAreaElement>) => {
    const el = e.currentTarget
    const start = el.selectionStart
    const collapsed = start === el.selectionEnd
    if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault()
      const next = [...items]
      next.splice(i, 1, el.value.slice(0, start), el.value.slice(el.selectionEnd))
      onChange(next)
      setFocus({ i: i + 1, at: 0 })
    } else if (e.key === 'Backspace' && collapsed && start === 0 && i > 0) {
      e.preventDefault()
      const above = items[i - 1]!
      const next = [...items]
      next.splice(i - 1, 2, above + el.value)
      onChange(next)
      setFocus({ i: i - 1, at: above.length })
    } else if (e.key === 'Backspace' && el.value === '' && items.length > 1) {
      e.preventDefault()
      onChange(items.filter((_, j) => j !== i))
      setFocus({ i: 0, at: 0 })
    } else if (e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
      e.preventDefault()
      const to = i + (e.key === 'ArrowUp' ? -1 : 1)
      if (to < 0 || to >= items.length) return
      move(i, to)
      setFocus({ i: to, at: start })
    } else if (e.key === 'ArrowUp' && collapsed && start === 0 && i > 0) {
      e.preventDefault()
      setFocus({ i: i - 1, at: Infinity })
    } else if (e.key === 'ArrowDown' && collapsed && start === el.value.length && i < items.length - 1) {
      e.preventDefault()
      setFocus({ i: i + 1, at: Infinity })
    }
  }

  const paste = (i: number) => (e: ClipboardEvent<HTMLTextAreaElement>) => {
    const pasted = pastedLines(e.clipboardData.getData('text/plain'))
    if (pasted.length < 2) return
    e.preventDefault()
    const el = e.currentTarget
    const last = pasted[pasted.length - 1]!
    const lines = [el.value.slice(0, el.selectionStart) + pasted[0], ...pasted.slice(1, -1), last + el.value.slice(el.selectionEnd)]
    const kept = lines.filter((l) => l.trim())
    const next = [...items]
    next.splice(i, 1, ...(kept.length ? kept : ['']))
    onChange(next)
    setFocus({ i: i + Math.max(kept.length - 1, 0), at: Infinity })
  }

  return (
    <div>
      <ul className="m-0 grid list-none gap-px p-0">
        {items.map((line, i) => (
          <li
            key={i}
            className={cx(
              'group/line relative flex items-start gap-0.5 rounded-md',
              over === i && dragging !== null && dragging !== i && 'shadow-[inset_0_2px_0_var(--brand)]',
              dragging === i && 'opacity-40',
            )}
            onDragOver={(e) => {
              if (dragging === null) return
              e.preventDefault()
              setOver(i)
            }}
            onDrop={(e) => {
              e.preventDefault()
              if (dragging !== null) move(dragging, i)
              setDragging(null)
              setOver(null)
            }}
          >
            <span
              draggable
              role="button"
              tabIndex={-1}
              title={dragLabel}
              aria-label={dragLabel}
              onDragStart={(e) => {
                e.dataTransfer.effectAllowed = 'move'
                const row = e.currentTarget.parentElement
                if (row) e.dataTransfer.setDragImage(row, 12, 12)
                setDragging(i)
              }}
              onDragEnd={() => {
                setDragging(null)
                setOver(null)
              }}
              className="mt-[7px] -ml-1 grid h-5 w-4 shrink-0 cursor-grab place-items-center rounded text-(--muted-foreground) opacity-0 transition-opacity group-hover/line:opacity-60 hover:!opacity-100 active:cursor-grabbing"
            >
              <GripVertical size={13} />
            </span>
            <span aria-hidden className="mt-[13px] size-[5px] shrink-0 rounded-full bg-(--foreground)/70" />
            <Text
              ref={(el) => {
                refs.current[i] = el
              }}
              value={line}
              placeholder={placeholder}
              aria-label={placeholder}
              onChange={(v) => onChange(items.map((x, j) => (j === i ? v : x)))}
              onKeyDown={keys(i)}
              onPaste={paste(i)}
              className="text-[13.5px]"
            />
            <button
              type="button"
              title={removeLabel}
              aria-label={removeLabel}
              onClick={() => onChange(items.filter((_, j) => j !== i))}
              className="mt-1 grid size-6 shrink-0 cursor-pointer place-items-center rounded-md text-(--muted-foreground) opacity-0 transition-opacity group-focus-within/line:opacity-100 group-hover/line:opacity-100 hover:bg-(--muted) hover:text-(--foreground)"
            >
              <X size={13} />
            </button>
          </li>
        ))}
      </ul>
      <AddButton
        onClick={() => {
          onChange([...items, ''])
          setFocus({ i: items.length, at: 0 })
        }}
      >
        {addLabel}
      </AddButton>
    </div>
  )
}

export function AddButton({ onClick, children }: { onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="mt-1 inline-flex cursor-pointer items-center gap-1 rounded-md px-1.5 py-1 text-[12.5px] font-medium text-(--brand-strong) hover:bg-(--brand-soft)"
    >
      <Plus size={14} />
      {children}
    </button>
  )
}

/** Skills as chips: Enter or a comma adds one, Backspace in the empty box takes the last off. */
export function Chips({
  items,
  onChange,
  placeholder,
  removeLabel,
}: {
  items: string[]
  onChange: (items: string[]) => void
  placeholder: string
  removeLabel: string
}) {
  const [typed, setTyped] = useState('')
  const add = (raw: string) => {
    const names = raw.split(',').map((s) => s.trim()).filter(Boolean)
    const next = [...items]
    for (const n of names) if (!next.some((x) => x.toLowerCase() === n.toLowerCase())) next.push(n)
    onChange(next)
    setTyped('')
  }
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {items.map((s, i) => (
        <span
          key={s + i}
          className="inline-flex items-center gap-0.5 rounded-md bg-(--tint) py-0.5 pr-0.5 pl-2 text-[12.5px] text-(--foreground)"
        >
          {s}
          <button
            type="button"
            aria-label={`${removeLabel} ${s}`}
            title={removeLabel}
            onClick={() => onChange(items.filter((_, j) => j !== i))}
            className="grid size-5 cursor-pointer place-items-center rounded text-(--muted-foreground) hover:bg-(--background) hover:text-(--foreground)"
          >
            <X size={12} />
          </button>
        </span>
      ))}
      <input
        value={typed}
        placeholder={placeholder}
        aria-label={placeholder}
        onChange={(e) => {
          if (e.target.value.includes(',')) add(e.target.value)
          else setTyped(e.target.value)
        }}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && typed.trim()) {
            e.preventDefault()
            add(typed)
          } else if (e.key === 'Backspace' && !typed && items.length) onChange(items.slice(0, -1))
        }}
        onBlur={() => typed.trim() && add(typed)}
        className={cx(ghost, 'w-0 min-w-[16ch] flex-1 text-[12.5px]')}
      />
    </div>
  )
}

/** Month and year, as the profile keeps them (month optional). */
export function MonthYear({
  month,
  year,
  onChange,
  locale,
  monthLabel,
  yearLabel,
  withMonth = true,
}: {
  month?: number
  year?: number
  onChange: (month: number | undefined, year: number | undefined) => void
  locale: string
  monthLabel: string
  yearLabel: string
  withMonth?: boolean
}) {
  const months = monthNames(locale)
  return (
    <span className="inline-flex items-center gap-0.5">
      {withMonth && (
        <select
          aria-label={monthLabel}
          value={month ?? ''}
          onChange={(e) => onChange(e.target.value ? Number(e.target.value) : undefined, year)}
          className={cx(ghost, 'cursor-pointer appearance-none px-1 text-[12.5px] text-(--muted-foreground)')}
        >
          <option value="">{monthLabel}</option>
          {months.map((m, i) => (
            <option key={i} value={i + 1}>
              {m}
            </option>
          ))}
        </select>
      )}
      <input
        inputMode="numeric"
        aria-label={yearLabel}
        placeholder={yearLabel}
        value={year ?? ''}
        onChange={(e) => {
          const digits = e.target.value.replace(/\D/g, '').slice(0, 4)
          onChange(month, digits ? Number(digits) : undefined)
        }}
        className={cx(ghost, 'w-[6ch] px-1 text-[12.5px] text-(--muted-foreground) tabular-nums')}
      />
    </span>
  )
}

const monthCache = new Map<string, string[]>()
function monthNames(locale: string): string[] {
  let names = monthCache.get(locale)
  if (!names) {
    let format: Intl.DateTimeFormat
    try {
      format = new Intl.DateTimeFormat(locale, { month: 'short', timeZone: 'UTC' })
    } catch {
      format = new Intl.DateTimeFormat('en', { month: 'short', timeZone: 'UTC' })
    }
    names = Array.from({ length: 12 }, (_, i) => format.format(new Date(Date.UTC(2020, i, 15))))
    monthCache.set(locale, names)
  }
  return names
}

/** A small icon button that shows while the block (`group/block`) is pointed at or focused. */
export function BlockAction({
  label,
  onClick,
  disabled,
  children,
}: {
  label: string
  onClick: () => void
  disabled?: boolean
  children: ReactNode
}) {
  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      disabled={disabled}
      onClick={onClick}
      className="grid size-7 shrink-0 cursor-pointer place-items-center rounded-md text-(--muted-foreground) opacity-0 transition-opacity group-focus-within/block:opacity-100 group-hover/block:opacity-100 hover:bg-(--muted) hover:text-(--foreground) focus-visible:opacity-100 disabled:cursor-not-allowed disabled:opacity-0 disabled:group-hover/block:opacity-30"
    >
      {children}
    </button>
  )
}
