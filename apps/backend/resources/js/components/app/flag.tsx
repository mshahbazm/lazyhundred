// A country's flag by its ISO code, as a small picture from our own files (flag emoji don't draw on
// Windows). Only the flags shown are downloaded; a code with no flag draws nothing.
import { cn } from '@/lib/cn'

const FLAGS = import.meta.glob<string>('/node_modules/country-flag-icons/3x2/*.svg', {
  query: '?url&no-inline',
  import: 'default',
  eager: true,
})

export function Flag({ code, className }: { code: string; className?: string }) {
  const src = FLAGS[`/node_modules/country-flag-icons/3x2/${code.toUpperCase()}.svg`]
  if (!src) return null
  return (
    <img
      src={src}
      alt=""
      loading="lazy"
      className={cn('h-3.5 w-[1.3125rem] shrink-0 rounded-[3px] object-cover ring-1 ring-foreground/10', className)}
    />
  )
}
