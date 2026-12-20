// Design-system primitives for the side panel.
//
// Styled with Tailwind against the theme in styles.css, so a class name can no
// longer be written in markup and forgotten in CSS — the failure that produced
// an unstyled segmented control, chevrons that never picked up their colour,
// and a `sm` where `small` was meant.
//
// Only things that repeat or carry behaviour live here. One-off spans stay
// inline, which is how the rest of this codebase is written.

import {
  ArrowUp, BriefcaseBusiness, Check, ChevronLeft, ChevronRight, FileText,
  Pencil, Plus, Send, Settings, SlidersHorizontal, UserRound, X, Zap,
} from 'lucide-react'
import { ReactNode, useEffect, useRef, useState } from 'react'
import { Dialog } from '@base-ui-components/react/dialog'
import { Select as BaseSelect } from '@base-ui-components/react/select'
import { Popover } from '@base-ui-components/react/popover'
import { cn } from '../lib/cn'

/* ---------- icons ---------- */

const ICONS = {
  chev: ChevronRight, back: ChevronLeft, plus: Plus, check: Check, up: ArrowUp,
  pen: Pencil, close: X, sliders: SlidersHorizontal, gear: Settings, bolt: Zap,
  doc: FileText, briefcase: BriefcaseBusiness,
}
export type IconName = keyof typeof ICONS

/** The LazyHundred mark: "100" on a blue tile drawn as a face. The zeros are
 * sleepy eyes; the 1 curves into the smile. Same drawing as the website's
 * `Mark.astro` and the toolbar icons; keep them in step. */
export function AppMark({ className }: { className?: string }) {
  return (
    <svg className={cn('block size-7 shrink-0', className)} viewBox="0 0 128 128" aria-hidden="true">
      <rect width="128" height="128" rx="30" fill="var(--brand)" />
      <g transform="translate(3 -1)">
        <path d="M19 42l9-8v36C28 86 42 96 64 96C84 96 98 90 104 82" fill="none" stroke="#fff" strokeWidth="9" strokeLinecap="round" strokeLinejoin="round" />
        {[61, 92].map((cx) => (
          <g key={cx}>
            <ellipse cx={cx} cy="55" rx="10.5" ry="16.5" fill="none" stroke="#fff" strokeWidth="9" />
            <path d={`M${cx - 10.5} 55a10.5 16.5 0 0 1 21 0z`} fill="#fff" />
          </g>
        ))}
      </g>
    </svg>
  )
}

export function Icon({ name, className }: { name: IconName; className?: string }) {
  const Glyph = ICONS[name]
  return <Glyph aria-hidden className={cn('size-4 shrink-0', className)} strokeWidth={1.8} />
}

const TABS = { settings: Settings, jobs: BriefcaseBusiness, apply: Send, profile: UserRound, cvs: FileText }

export function TabIcon({ name }: { name: keyof typeof TABS }) {
  const Glyph = TABS[name]
  return <Glyph aria-hidden className="size-[18px]" strokeWidth={1.8} />
}

/* ---------- buttons ---------- */

/** Variants were a list of CSS selectors sharing one base rule, which meant a
 *  typo like `sm` for `small` produced a full-size button and no error at all.
 *  They are values now, so a wrong one does not compile. */
const BUTTON_BASE =
  'inline-flex cursor-pointer items-center justify-center gap-[7px] rounded-field ' +
  'border border-transparent font-medium transition-all select-none ' +
  'active:translate-y-px disabled:pointer-events-none disabled:opacity-50'

const BUTTON_VARIANT = {
  // The brand blue, as on the website's main buttons.
  primary: 'bg-accent text-white hover:bg-accent-dark',
  ghost: 'border-line bg-bg text-fg hover:bg-hover',
  plain: 'bg-transparent text-muted hover:bg-hover hover:text-fg',
  danger: 'bg-transparent text-bad hover:bg-bad/10',
  destructive: 'bg-bad text-white hover:bg-bad/85',
  link: 'bg-transparent p-0 text-[12.5px] text-accent hover:underline',
} as const

const BUTTON_SIZE = {
  md: 'min-h-10 px-3.5 py-2.5 text-[13.5px]',
  sm: 'min-h-[34px] px-3 py-[7px] text-[12.5px]',
  lg: 'min-h-[46px] w-full px-3.5 py-2.5 text-[14.5px]',
  none: 'min-h-0',
} as const

export type ButtonVariant = keyof typeof BUTTON_VARIANT
export type ButtonSize = keyof typeof BUTTON_SIZE

export function Button({
  variant = 'primary',
  size = 'md',
  wide,
  className,
  ...rest
}: {
  variant?: ButtonVariant
  size?: ButtonSize
  wide?: boolean
} & React.ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      className={cn(
        BUTTON_BASE,
        BUTTON_VARIANT[variant],
        BUTTON_SIZE[variant === 'link' ? 'none' : size],
        wide && 'w-full',
        className,
      )}
      {...rest}
    />
  )
}

/** Square icon-only button — back arrows, the gear, the + in a title bar. */
export function IconButton({
  icon,
  className,
  ...rest
}: { icon: IconName } & React.ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      className={cn(
        'grid size-7 shrink-0 cursor-pointer place-items-center rounded-md',
        'border-0 bg-transparent p-0 text-muted hover:bg-hover hover:text-fg',
        className,
      )}
      {...rest}
    >
      <Icon name={icon} />
    </button>
  )
}

/** The one back control for the whole panel. Always an arrow + a visible label,
 *  so every wizard and pushed screen reads the same. Two variants for our two
 *  layouts: `bar` sits in a screen header, `pill` stands alone in a wizard.
 *  Change the look here once and it changes everywhere. */
export function BackButton({
  label,
  variant = 'bar',
  className,
  ...rest
}: {
  label: string
  variant?: 'bar' | 'pill'
} & React.ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      type="button"
      {...rest}
      className={cn(
        'group inline-flex w-fit shrink-0 cursor-pointer items-center gap-1 border-0 bg-transparent',
        'text-muted transition-colors hover:text-fg disabled:cursor-default disabled:opacity-40',
        variant === 'pill'
          ? '-ml-2 rounded-full py-1.5 pl-2 pr-3.5 text-[13px] font-medium hover:bg-hover disabled:hover:bg-transparent'
          : '-ml-1 rounded-md px-1 py-0.5 text-sm font-semibold hover:bg-hover',
        className,
      )}
    >
      <svg
        width="16"
        height="16"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2.25"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-hidden="true"
        className="transition-transform group-hover:-translate-x-0.5"
      >
        <path d="M15 18l-6-6 6-6" />
      </svg>
      {label}
    </button>
  )
}

/** The x beside a repeatable row. Muted until hovered, then clearly a delete. */
export function RemoveButton({
  label,
  onClick,
  className,
}: {
  label: string
  onClick: () => void
  className?: string
}) {
  return (
    <button
      aria-label={label}
      onClick={onClick}
      className={cn(
        'grid size-[30px] shrink-0 cursor-pointer place-items-center rounded-[7px]',
        'border-0 bg-transparent p-0 text-faint hover:bg-hover hover:text-bad',
        className,
      )}
    >
      <Icon name="close" className="size-[13px]" />
    </button>
  )
}

/* ---------- navigation ---------- */

/** A per-tab screen stack. 'root' is always the bottom of the stack, so
 *  `back()` can never empty it and leave nothing rendered. */
export function useStack(): {
  screen: string
  depth: number
  push: (s: string) => void
  back: () => void
  reset: () => void
} {
  const [stack, setStack] = useState<string[]>(['root'])
  return {
    screen: stack[stack.length - 1],
    depth: stack.length,
    push: (s) => setStack((v) => [...v, s]),
    back: () => setStack((v) => (v.length > 1 ? v.slice(0, -1) : v)),
    reset: () => setStack(['root']),
  }
}

/* ---------- layout shells ---------- */

const BAR = 'flex flex-none items-center gap-2 border-b border-line bg-bg'

/** Header for a tab's root screen: wordmark left, actions right. */
export function TopBar({ title, right }: { title: string; right?: ReactNode }) {
  return (
    <div className={cn(BAR, 'min-h-[52px] px-4 py-2')}>
      <AppMark className="size-6 shrink-0" />
      <div className="text-[15px] font-[650] tracking-[-0.015em]">{title}</div>
      {right && <div className="ml-auto flex min-w-0 items-center gap-1.5">{right}</div>}
    </div>
  )
}

/** Header for a pushed screen: back arrow, title, optional right slot. */
export function ScreenHead({
  title,
  onBack,
  right,
  backLabel,
}: {
  title: string
  onBack: () => void
  right?: ReactNode
  backLabel: string
}) {
  return (
    <div className={cn(BAR, 'px-3.5 py-[11px] text-sm font-semibold')}>
      <BackButton variant="bar" label={backLabel} onClick={onBack} />
      <span className="min-w-0 truncate text-muted">{title}</span>
      {right && (
        <span className="ml-auto shrink-0 text-[11.5px] font-semibold text-muted tabular-nums">{right}</span>
      )}
    </div>
  )
}

/** The scrolling area of a screen. Resets scroll whenever the screen changes,
 *  so a pushed view never opens halfway down.
 *
 *  One rhythm for the whole panel: 20px between sections. Sections set no outer
 *  margins of their own, so nothing can double up or collapse. */
export function Body({ children, center, screen, className }: { children: ReactNode; className?: string; center?: boolean; screen?: string }) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (ref.current) ref.current.scrollTop = 0
  }, [screen])
  return (
    <div
      ref={ref}
      className={cn(
        'mx-auto flex min-h-0 w-full max-w-[640px] flex-1 flex-col overflow-y-auto',
        'gap-5 px-3.5 pt-4 pb-7',
        '*:shrink-0',
        center && 'justify-center-safe',
        className,
      )}
    >
      {children}
    </div>
  )
}

/* ---------- rows ---------- */

/** The bordered container a set of Rows sits in. */
export function Rows({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={cn('overflow-hidden rounded-card border border-line bg-bg', className)}>{children}</div>
}

/** One row in a bordered list. With `onClick` it's a button that pushes a
 *  screen and shows a chevron; without, it's a static line. */
export function Row({
  title,
  sub,
  onClick,
  right,
  warn,
  lead,
  tall,
}: {
  title: ReactNode
  sub?: ReactNode
  onClick?: () => void
  right?: ReactNode
  /** Amber dot: this row needs attention. */
  warn?: boolean
  /** Leading slot — a fit score, a tick. */
  lead?: ReactNode
  tall?: boolean
}) {
  const inner = (
    <>
      {lead}
      <span className="flex min-w-0 flex-1 flex-col gap-px">
        <span className="truncate text-[13.5px] font-semibold">{title}</span>
        {sub && <span className="truncate text-[11.5px] text-muted">{sub}</span>}
      </span>
      {warn && <span className="size-[7px] shrink-0 rounded-full bg-warn" />}
      {right}
      {onClick && <Icon name="chev" className="text-faint" />}
    </>
  )
  const shared = cn(
    'flex w-full items-center gap-2.5 border-0 border-b border-line bg-bg px-3 text-left',
    'last:border-b-0',
    tall ? 'py-[13px]' : 'py-[11px]',
  )
  if (!onClick) return <div className={shared}>{inner}</div>
  return (
    <button className={cn(shared, 'cursor-pointer hover:bg-hover')} onClick={onClick}>
      {inner}
    </button>
  )
}

/** A full-width choice card: a title and a line of explanation. Used wherever
 *  the panel asks "which of these do you want" — the new-CV sheet, the
 *  wizard's forks. Six copies of the same markup before this. */
export function BigChoice({
  title,
  sub,
  right,
  disabled,
  onClick,
}: {
  title: ReactNode
  sub: ReactNode
  /** A small badge or status label on the right. */
  right?: ReactNode
  disabled?: boolean
  onClick: () => void
}) {
  return (
    <button
      onClick={onClick}
      disabled={disabled}
      className={cn(
        'flex w-full cursor-pointer flex-col gap-1 rounded-card border border-line bg-bg p-[13px] text-left',
        'hover:border-line-strong hover:bg-hover',
        'disabled:cursor-default disabled:opacity-85 disabled:hover:border-line disabled:hover:bg-bg',
      )}
    >
      <span className="flex items-center gap-2 text-sm font-[650]">
        {title}
        {right}
      </span>
      <span className="text-xs leading-[1.45] text-muted">{sub}</span>
    </button>
  )
}

/* ---------- form fields ---------- */

/** The one input look. Exported because ChipInput and ListEditor compose it;
 *  screens should reach for Input/Textarea instead, which cannot be forgotten
 *  the way a hand-applied class can. */
export const FIELD =
  'w-full rounded-field border border-line-strong bg-bg px-3 py-2.5 text-[13.5px] text-fg transition-colors ' +
  'placeholder:text-faint focus:border-primary focus:ring-3 focus:ring-primary/50 focus:outline-none'

/** A single-line field. */
export function Input({ className, ...rest }: React.InputHTMLAttributes<HTMLInputElement>) {
  return <input className={cn(FIELD, className)} {...rest} />
}

/** A multi-line field. Resizes vertically only — horizontal resize in a 400px
 *  panel just breaks the layout. */
export function Textarea({ className, ...rest }: React.TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return <textarea className={cn(FIELD, 'min-h-16 resize-y leading-normal', className)} {...rest} />
}

/** Label above a field. Wraps its control, so clicking the text focuses it
 *  without anyone having to remember a matching htmlFor/id pair. */
export function Label({ className, children, ...rest }: React.LabelHTMLAttributes<HTMLLabelElement>) {
  return (
    <label className={cn('flex flex-col gap-[5px] text-[11.5px] font-semibold text-muted', className)} {...rest}>
      {children}
    </label>
  )
}

/** A checkbox and its text, as one target. */
export function Checkbox({
  label,
  className,
  ...rest
}: { label: ReactNode } & React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <label className={cn('flex cursor-pointer items-center gap-2 rounded-md px-0.5 py-1 text-[13px] hover:bg-hover', className)}>
      <input type="checkbox" className="accent-accent" {...rest} />
      <span>{label}</span>
    </label>
  )
}

const CARD_PAD = { none: '', sm: 'p-3', md: 'p-3.5' } as const

/** A bordered surface. The panel has exactly one card look, and this is it —
 *  which is the point, since the same box was being spelled out with slightly
 *  different radii and padding in two dozen places. */
export function Card({
  pad = 'sm',
  className,
  children,
  ...rest
}: {
  pad?: keyof typeof CARD_PAD
  children: ReactNode
} & React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div className={cn('flex flex-col gap-2 rounded-card border border-line bg-bg', CARD_PAD[pad], className)} {...rest}>
      {children}
    </div>
  )
}

/** Short tokens — skills, industries, the tech used in a role.
 *
 *  Replaces "comma separated", which makes the user learn a format and then
 *  makes a typo in it silently merge two skills into one. Enter or comma
 *  commits, and blur commits too so a half-typed entry is not lost by tapping
 *  elsewhere.
 *
 *  Backspace only ever edits text. Token inputs conventionally let backspace on
 *  an empty box delete the previous token, but that destroys something the user
 *  never pointed at, off the very key they were already pressing to erase what
 *  they had typed. Removing a token is the x on the token. */
export function ChipInput({
  items,
  onChange,
  placeholder,
  removeLabel,
}: {
  items: string[]
  onChange: (next: string[]) => void
  placeholder: string
  removeLabel: string
}) {
  const [draft, setDraft] = useState('')

  const commit = () => {
    const value = draft.trim().replace(/,$/, '').trim()
    setDraft('')
    if (!value) return
    if (items.some((i) => i.toLowerCase() === value.toLowerCase())) return
    onChange([...items, value])
  }

  return (
    <div className="flex flex-col gap-2">
      {items.length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {items.map((item, i) => (
            <span
              key={`${item}-${i}`}
              className="inline-flex items-center gap-[5px] rounded-full border border-line bg-hover py-1 pr-1.5 pl-2.5 text-xs"
            >
              {item}
              <button
                aria-label={`${removeLabel} ${item}`}
                onClick={() => onChange(items.filter((_, j) => j !== i))}
                className="grid size-[17px] shrink-0 cursor-pointer place-items-center rounded-full border-0 bg-transparent p-0 text-faint hover:bg-active hover:text-bad"
              >
                <Icon name="close" className="size-[11px]" />
              </button>
            </span>
          ))}
        </div>
      )}
      <input
        className={FIELD}
        type="text"
        value={draft}
        placeholder={placeholder}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ',') {
            e.preventDefault()
            commit()
          }
        }}
      />
    </div>
  )
}

/** Sentence-length items — the achievements under a role, career highlights.
 *
 *  One box per item instead of one textarea holding all of them, so nobody has
 *  to know that a line break is what separates them. A new row is focused on
 *  add; an emptied row is dropped on blur rather than left as a blank line. */
export function ListEditor({
  items,
  onChange,
  placeholder,
  addLabel,
  removeLabel,
  max,
}: {
  items: string[]
  onChange: (next: string[]) => void
  placeholder: string
  addLabel: string
  removeLabel: string
  /** Cap, where one exists — career highlights are capped at three. */
  max?: number
}) {
  const [focusAt, setFocusAt] = useState(-1)
  const atMax = max !== undefined && items.length >= max

  const setAt = (i: number, value: string) => onChange(items.map((x, j) => (j === i ? value : x)))
  const removeAt = (i: number) => onChange(items.filter((_, j) => j !== i))

  return (
    <div className="flex flex-col gap-2">
      {items.map((item, i) => (
        <div key={i} className="flex items-start gap-1.5">
          <textarea
            rows={2}
            value={item}
            placeholder={placeholder}
            autoFocus={i === focusAt}
            className={cn(FIELD, 'min-h-[52px] resize-y leading-normal')}
            onChange={(e) => setAt(i, e.target.value)}
            onBlur={() => {
              if (!item.trim()) removeAt(i)
              setFocusAt(-1)
            }}
          />
          <RemoveButton label={removeLabel} onClick={() => removeAt(i)} className="mt-[5px]" />
        </div>
      ))}
      {!atMax && (
        <Button
          variant="ghost"
          size="sm"
          wide
          onClick={() => {
            setFocusAt(items.length)
            onChange([...items, ''])
          }}
        >
          <Icon name="plus" /> {addLabel}
        </Button>
      )}
    </div>
  )
}

/* ---------- sheet ---------- */

/** Bottom sheet. Asks a question before an action that costs something or
 *  deletes something.
 *
 *  Built on Base UI's Dialog rather than a div and a keydown listener, which is
 *  what this was. The hand-rolled version closed on Escape and on the scrim,
 *  and that was all: focus stayed wherever it had been, so a keyboard user
 *  tabbed straight out of the open sheet into the screen behind it, and a
 *  screen reader was never told a dialog had opened. Focus trapping, restoring
 *  focus on close, aria-modal, and locking the background scroll all come from
 *  the primitive. */
export function Sheet({
  title,
  sub,
  children,
  onClose,
  closeLabel,
}: {
  title: string
  sub?: string
  children: ReactNode
  onClose: () => void
  closeLabel: string
}) {
  return (
    <Dialog.Root open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Portal>
        <Dialog.Backdrop className="fixed inset-0 z-50 bg-fg/30" />
        <Dialog.Popup
          className={cn(
            'fixed inset-x-0 bottom-0 z-50 mx-auto flex w-full max-w-[640px] flex-col gap-2.5',
            'rounded-t-2xl bg-bg px-3.5 pt-[18px] pb-4 shadow-[0_-8px_30px_rgba(10,22,51,0.16)]',
            'focus:outline-none',
          )}
        >
          <Dialog.Title className="text-[17px] font-[650] tracking-[-0.015em]">{title}</Dialog.Title>
          {sub && (
            <Dialog.Description className="-mt-1.5 mb-1 text-[12.5px] text-muted">{sub}</Dialog.Description>
          )}
          {children}
          {/* The safe choice, where a mis-tap is most likely to land. */}
          <Dialog.Close
            render={
              <Button variant="plain" wide>
                {closeLabel}
              </Button>
            }
          />
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

/* ---------- select ---------- */

/** A dropdown that is a real listbox.
 *
 *  A native <select> cannot be styled consistently across platforms — the
 *  chevron we drew was a background image sitting behind the browser's own
 *  control. Base UI renders a button and a listbox we own completely, with the
 *  arrow keys, typeahead, and aria-activedescendant that a native select gives
 *  you for free and a div never does. */
export function Select<T extends string>({
  value,
  onChange,
  options,
  className,
  'aria-label': ariaLabel,
}: {
  value: T
  onChange: (v: T) => void
  options: { value: T; label: string }[]
  className?: string
  'aria-label'?: string
}) {
  const current = options.find((o) => o.value === value)
  return (
    <BaseSelect.Root value={value} onValueChange={(v) => onChange(v as T)}>
      <BaseSelect.Trigger
        aria-label={ariaLabel}
        className={cn(
          'flex w-full cursor-pointer items-center justify-between gap-2 rounded-field border border-line-strong',
          'bg-bg px-3 py-2.5 text-left text-[13.5px] text-fg',
          'focus-visible:border-primary focus-visible:ring-3 focus-visible:ring-primary/50 focus-visible:outline-none',
          className,
        )}
      >
        <BaseSelect.Value className="block min-w-0 truncate">{current?.label ?? value}</BaseSelect.Value>
        <BaseSelect.Icon>
          <Icon name="chev" className="rotate-90 text-muted" />
        </BaseSelect.Icon>
      </BaseSelect.Trigger>
      <BaseSelect.Portal>
        <BaseSelect.Positioner sideOffset={4} className="z-50">
          <BaseSelect.Popup className="max-h-[40vh] min-w-[var(--anchor-width)] overflow-y-auto rounded-card border border-line bg-bg p-1 shadow-lift-hover">
            {options.map((o) => (
              <BaseSelect.Item
                key={o.value}
                value={o.value}
                className={cn(
                  'flex cursor-pointer items-center gap-2 rounded-md px-2.5 py-2 text-[13px] outline-none',
                  'data-[highlighted]:bg-hover data-[selected]:font-semibold',
                )}
              >
                <BaseSelect.ItemIndicator className="flex size-3.5 shrink-0 items-center justify-center text-accent">
                  <Icon name="check" className="size-3.5" />
                </BaseSelect.ItemIndicator>
                <BaseSelect.ItemText
                  className={cn(!options.some((x) => x.value === value) && 'ml-0')}
                >
                  {o.label}
                </BaseSelect.ItemText>
              </BaseSelect.Item>
            ))}
          </BaseSelect.Popup>
        </BaseSelect.Positioner>
      </BaseSelect.Portal>
    </BaseSelect.Root>
  )
}

/** A pick-one list with a search box, for long lists (countries): type to
 *  narrow it, tap to choose. */
export function SearchSelect<T extends string>({
  value,
  onChange,
  options,
  placeholder,
  searchLabel,
  emptyLabel,
}: {
  value: T
  onChange: (v: T) => void
  options: { value: T; label: string }[]
  placeholder: string
  searchLabel: string
  emptyLabel: string
}) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const current = options.find((o) => o.value === value && o.value !== '')
  const q = query.trim().toLocaleLowerCase()
  const shown = options.filter((o) => o.value !== '' && (!q || o.label.toLocaleLowerCase().includes(q)))
  return (
    <Popover.Root
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (next) setQuery('')
      }}
    >
      <Popover.Trigger
        className={cn(
          'flex w-full cursor-pointer items-center justify-between gap-2 rounded-field border border-line-strong',
          'bg-bg px-3 py-2.5 text-left text-[13.5px] text-fg',
          'focus-visible:border-primary focus-visible:ring-3 focus-visible:ring-primary/50 focus-visible:outline-none',
        )}
      >
        <span className={cn('min-w-0 truncate', !current && 'text-muted')}>{current?.label ?? placeholder}</span>
        <Icon name="chev" className="rotate-90 text-muted" />
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Positioner sideOffset={4} className="z-50">
          <Popover.Popup className="flex max-h-[50vh] w-[var(--anchor-width)] flex-col rounded-card border border-line bg-bg p-1 shadow-lift-hover outline-none">
            <input
              autoFocus
              value={query}
              placeholder={searchLabel}
              aria-label={searchLabel}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && shown[0]) {
                  e.preventDefault()
                  onChange(shown[0].value)
                  setOpen(false)
                }
              }}
              className="mb-1 w-full flex-none rounded-md border border-line-strong bg-bg px-2.5 py-2 text-[13px] outline-none focus-visible:border-primary"
            />
            <div className="min-h-0 overflow-y-auto">
              {shown.length === 0 && <p className="m-0 px-2.5 py-2 text-[13px] text-muted">{emptyLabel}</p>}
              {shown.map((o) => (
                <button
                  key={o.value}
                  type="button"
                  onClick={() => {
                    onChange(o.value)
                    setOpen(false)
                  }}
                  className={cn(
                    'flex w-full cursor-pointer items-center gap-2 rounded-md px-2.5 py-2 text-left text-[13px] hover:bg-hover',
                    o.value === value && 'font-semibold',
                  )}
                >
                  <span className="flex size-3.5 shrink-0 items-center justify-center text-accent">
                    {o.value === value && <Icon name="check" className="size-3.5" />}
                  </span>
                  {o.label}
                </button>
              ))}
            </div>
          </Popover.Popup>
        </Popover.Positioner>
      </Popover.Portal>
    </Popover.Root>
  )
}

/* ---------- small repeated pieces ---------- */

/** A filled progress bar — profile strength, an apply run.
 *
 *  The fill is a child element, which is exactly what the migration lost: the
 *  old CSS coloured it with `.meter-bar i`, and converting the parent to
 *  utilities left two bars rendering an invisible fill. Keeping both halves in
 *  one component is what stops that happening again. */
export function Bar({ percent, className }: { percent: number; className?: string }) {
  return (
    <div className={cn('h-1.5 overflow-hidden rounded-[3px] bg-active', className)}>
      <i className="block h-full rounded-[3px] bg-accent" style={{ width: `${percent}%` }} />
    </div>
  )
}

const CHIP_TONE = {
  plain: 'bg-hover text-muted',
  amber: 'bg-warn-bg text-warn',
  accent: 'bg-accent-soft text-accent',
  dim: 'bg-hover text-faint',
} as const

/** Small square-ish tag: a skill, a tool, a gap. */
export function Chip({
  tone = 'plain',
  onClick,
  children,
}: {
  tone?: keyof typeof CHIP_TONE
  onClick?: () => void
  children: ReactNode
}) {
  const cls = cn(
    'inline-block rounded-[5px] px-[7px] py-[2.5px] text-[11px] whitespace-nowrap',
    CHIP_TONE[tone],
  )
  if (!onClick) return <span className={cls}>{children}</span>
  return (
    <button className={cn(cls, 'cursor-pointer border-0 hover:brightness-95')} onClick={onClick}>
      {children}
    </button>
  )
}

const PILL_TONE = {
  good: 'bg-good-bg text-good',
  flat: 'bg-hover text-muted',
  amber: 'bg-warn-bg text-warn',
  accent: 'bg-accent-soft text-accent',
} as const

/** Rounded status label: Default, Applied, Current, Coming soon. */
export function Pill({ tone = 'flat', children }: { tone?: keyof typeof PILL_TONE; children: ReactNode }) {
  return (
    <span
      className={cn(
        'inline-block rounded-full px-2 py-[3px] text-[10.5px] font-[650] whitespace-nowrap',
        PILL_TONE[tone],
      )}
    >
      {children}
    </span>
  )
}

/** Count badge on the right of a row. */
export function Count({ children, warn }: { children: ReactNode; warn?: boolean }) {
  return (
    <span
      className={cn(
        'rounded-full px-2 py-0.5 text-[11.5px] font-[650] whitespace-nowrap',
        warn ? 'bg-warn-bg text-warn' : 'bg-hover text-muted',
      )}
    >
      {children}
    </span>
  )
}

/** Segmented filter over one list. Same data, several views — not several
 *  places. Segments ellipsis rather than wrap, so a long label cannot push the
 *  control onto two lines. */
export function Segments<T extends string>({
  value,
  options,
  onChange,
}: {
  value: T
  options: { value: T; label: string }[]
  onChange: (v: T) => void
}) {
  return (
    <div className="flex gap-[3px] rounded-card bg-hover p-[3px]">
      {options.map((o) => (
        <button
          key={o.value}
          aria-pressed={o.value === value}
          onClick={() => onChange(o.value)}
          className={cn(
            'min-w-0 grow basis-auto truncate rounded-lg border-0 px-2.5 py-[7px] text-center text-xs font-semibold transition-colors',
            o.value === value
              ? 'bg-bg text-fg shadow-[0_1px_2px_rgba(10,22,51,0.08)]'
              : 'cursor-pointer bg-transparent text-muted hover:text-fg',
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  )
}

/** Multi-select from a fixed set — tap a pill to add/remove it. The counterpart
 *  to Select (one) and Segments (one, segmented) for the "pick any of these"
 *  case. Wraps to as many rows as needed. */
export function ToggleChips<T extends string>({
  values,
  options,
  onChange,
}: {
  values: T[]
  options: { value: T; label: string }[]
  onChange: (next: T[]) => void
}) {
  const toggle = (v: T) => onChange(values.includes(v) ? values.filter((x) => x !== v) : [...values, v])
  return (
    <div className="flex flex-wrap gap-1.5">
      {options.map((o) => {
        const on = values.includes(o.value)
        return (
          <button
            key={o.value}
            type="button"
            aria-pressed={on}
            onClick={() => toggle(o.value)}
            className={cn(
              'cursor-pointer rounded-field border px-3 py-1.5 text-[13px] transition-colors',
              on
                ? 'border-accent/50 bg-accent-soft font-medium text-accent-dark'
                : 'border-transparent bg-hover text-fg hover:bg-active',
            )}
          >
            {o.label}
          </button>
        )
      })}
    </div>
  )
}

/** A short explaining paragraph under a heading or above a control. */
export function Lede({ children }: { children: ReactNode }) {
  return <p className="m-0 text-[12.5px] leading-normal text-muted">{children}</p>
}

/** A section label over a group of rows. */
export function GroupTitle({ children }: { children: ReactNode }) {
  return <h3 className="m-0 text-sm font-semibold text-fg">{children}</h3>
}

// ─── Jobs filters ────────────────────────────────────────────────────────────
// Building blocks for the Jobs tab's filters: the active-filter chips and the
// titled groups inside the Filters sheet.

/** An active filter, shown so it's never hidden: its name and an × that removes it. */
export function RemovableChip({ children, onRemove, removeLabel }: { children: ReactNode; onRemove: () => void; removeLabel: string }) {
  return (
    <span className="inline-flex max-w-full items-center gap-0.5 rounded-full border border-accent/15 bg-wash py-1 pr-1 pl-2.5 text-xs font-medium text-accent-dark">
      <span className="truncate">{children}</span>
      <button
        type="button"
        onClick={onRemove}
        aria-label={removeLabel}
        title={removeLabel}
        className="grid size-[18px] shrink-0 cursor-pointer place-items-center rounded-full border-0 bg-transparent text-accent hover:bg-bg/70"
      >
        <Icon name="close" className="size-3" />
      </button>
    </span>
  )
}

/** One titled group of choices in a filter sheet. */
export function FilterSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-2">
      <h3 className="m-0 text-sm font-semibold text-fg">{title}</h3>
      {children}
    </section>
  )
}
