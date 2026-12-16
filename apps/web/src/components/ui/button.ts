import { cn } from '../../lib/cn'

// Classes rather than a component: any element (a link, a button) can look
// like one.
const variants = {
  primary: 'bg-blue text-white shadow-[inset_0_1px_0_rgb(255_255_255/0.25),0_10px_24px_-10px_rgb(11_99_229/0.9)] hover:bg-blue-dark',
  dark: 'bg-navy text-white hover:bg-navy-2',
  outline: 'bg-paper text-ink shadow-[inset_0_0_0_1.5px_var(--color-sky-2)] hover:bg-sky',
  light: 'bg-white text-royal shadow-[0_10px_24px_-10px_rgb(6_20_51/0.6)] hover:bg-sky',
  ghost: 'text-white shadow-[inset_0_0_0_1.5px_rgb(255_255_255/0.45)] hover:bg-white/10',
  quiet: 'text-muted hover:text-ink',
} as const

const sizes = {
  sm: 'h-9 px-4 text-[14px]',
  md: 'h-11 px-5 text-[15px]',
  lg: 'h-12 px-6 text-base',
} as const

export function button({
  variant = 'primary',
  size = 'md',
  className,
}: { variant?: keyof typeof variants; size?: keyof typeof sizes; className?: string } = {}) {
  return cn(
    'inline-flex shrink-0 items-center justify-center gap-2 rounded-full font-semibold whitespace-nowrap transition-colors',
    variants[variant],
    sizes[size],
    className,
  )
}
