import { Link } from '@inertiajs/react'
import { FORMATS, TEMPLATES, templateFormat, type FormatId, type ResumeTemplate } from '@lazyhundred/cv/catalogue'
import type { Profile } from '@lazyhundred/shared/profile'
import { ArrowRightIcon, CheckIcon, FileWarningIcon } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Spinner } from '@/components/app/page'
import { useT, type Messages } from '@/i18n'
import { cn } from '@/lib/cn'
import { drawCv, masterOf, pagesOf, type CvContent } from './draw'

const samples = import.meta.glob<string>('./samples/*.webp', { eager: true, query: '?url', import: 'default' })

export const slugs = { ats: 'standard', europass: 'europass', lebenslauf: 'continental' } as const
export type Format = 'all' | 'home' | (typeof slugs)[FormatId]
export const formatOf = (tpl: ResumeTemplate) => slugs[templateFormat(tpl)]
export const templateName = (t: Messages['cvs'], id: string) => t.templates[id as keyof typeof t.templates] ?? id

type Drawing = { profile: Profile; content?: CvContent }

// Keep images only for this profile and CV. Jobs still waiting when a filter changes can be skipped.
export function previewsFor(drawing: Drawing | null) {
  const images = new Map<string, string>()
  let queue = Promise.resolve()
  return async (id: string, large: boolean, cancelled: () => boolean) => {
    if (!drawing) return samples[`./samples/${id}.webp`]
    const key = large ? id + '-large' : id
    const next = queue.then(async () => {
      if (cancelled() || images.has(key)) return
      const { profile, content } = drawing
      const pdf = await drawCv(profile, content ?? (await masterOf(profile)), id)
      const [src] = await pagesOf(pdf, large ? 1100 : 600, 1)
      if (src) images.set(key, src)
    })
    queue = next.catch(() => undefined)
    await next
    return images.get(key)
  }
}

type Preview = ReturnType<typeof previewsFor>

export function Thumbnail({ id, preview, large = false }: { id: string; preview: Preview; large?: boolean }) {
  const t = useT().cvs
  const box = useRef<HTMLDivElement>(null)
  const [src, setSrc] = useState<string>()
  const [loaded, setLoaded] = useState(false)
  const [failed, setFailed] = useState(false)
  const [attempt, retry] = useState(0)
  useEffect(() => {
    let cancelled = false
    setSrc(undefined)
    setLoaded(false)
    setFailed(false)
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (!entry.isIntersecting) return
        observer.disconnect()
        preview(id, large, () => cancelled).then(
          (image) => {
            if (!cancelled) {
              if (image) setSrc(image)
              else setFailed(true)
            }
          },
          () => !cancelled && setFailed(true),
        )
      },
      { rootMargin: '240px' },
    )
    observer.observe(box.current!)
    return () => {
      cancelled = true
      observer.disconnect()
    }
  }, [id, preview, large, attempt])
  return (
    <div
      ref={box}
      aria-busy={!loaded && !failed}
      className="relative aspect-[210/297] w-full overflow-hidden rounded-lg border bg-white shadow-card"
    >
      {src && !failed && (
        <img
          src={src}
          alt={templateName(t, id)}
          className="size-full object-contain object-top"
          onLoad={() => setLoaded(true)}
          onError={() => setFailed(true)}
        />
      )}
      {failed ? (
        <div className="relative z-10 flex h-full flex-col items-center justify-center gap-2 p-3 text-center text-sm text-muted-foreground">
          <FileWarningIcon aria-hidden="true" />
          {t.previewFailed}
          <button type="button" onClick={() => retry(attempt + 1)} className="font-medium text-brand-strong underline">
            {t.tryAgain}
          </button>
        </div>
      ) : (
        !loaded && (
          <div className="absolute inset-0 bg-white p-[9%]">
            <div aria-hidden="true" className="space-y-3 motion-safe:animate-pulse">
              <div className="h-4 w-3/5 rounded bg-muted" />
              <div className="h-2 w-2/5 rounded bg-muted" />
              {[0, 1, 2].map((n) => (
                <div key={n} className="space-y-2 border-t pt-3">
                  <div className="h-2 w-1/3 rounded bg-muted" />
                  <div className="h-1.5 rounded bg-tint" />
                  <div className="h-1.5 w-4/5 rounded bg-tint" />
                </div>
              ))}
            </div>
            <span className="absolute inset-0 flex items-center justify-center">
              <span className="flex items-center gap-2 rounded-full border bg-background px-3 py-2 text-xs font-medium shadow-sm">
                <Spinner className="motion-reduce:animate-none" />
                {t.previewLoading}
              </span>
            </span>
          </div>
        )
      )}
    </div>
  )
}

export function TemplatePicker({
  format,
  preview,
  current,
  href,
}: {
  format: Format
  preview: Preview
  current?: string
  href: (format: Format, id?: string) => string
}) {
  const t = useT().cvs
  const featured = format === 'home'
  const shown = featured
    ? FORMATS.map((f) => TEMPLATES.find((tpl) => templateFormat(tpl) === f.id)!)
    : TEMPLATES.filter((tpl) => format === 'all' || formatOf(tpl) === format)
  return (
    <section className="@container space-y-5">
      {!featured && (
        <nav
          aria-label={t.designTitle}
          className="grid grid-cols-2 gap-1 border-b pb-3 text-center @min-[30rem]:flex @min-[30rem]:flex-wrap"
        >
          {(['all', ...FORMATS.map((f) => slugs[f.id])] as const).map((slug, i) => (
            <Link
              key={slug}
              href={href(slug)}
              aria-current={format === slug ? 'page' : undefined}
              className={cn(
                'rounded-lg px-3 py-2 text-sm font-medium transition-colors hover:bg-tint',
                format === slug ? 'bg-brand-soft text-brand-strong' : 'text-muted-foreground',
              )}
            >
              {i === 0 ? t.allDesigns : t[FORMATS[i - 1].labelKey]}
            </Link>
          ))}
        </nav>
      )}
      <ul className="grid grid-cols-1 gap-5 @min-[31rem]:grid-cols-2 @min-[48rem]:grid-cols-3">
        {shown.map((tpl) => (
          <li
            key={tpl.id}
            className="group relative rounded-2xl border bg-band p-3 transition-colors hover:border-brand/50 hover:bg-brand-wash focus-within:ring-2 focus-within:ring-brand"
          >
            <Thumbnail id={tpl.id} preview={preview} />
            <Link
              href={featured ? href(formatOf(tpl)) : href(format, tpl.id)}
              className="mt-3 flex items-center justify-between gap-2 px-1 pb-1 text-sm font-semibold outline-none after:absolute after:inset-0 after:rounded-2xl group-hover:text-brand-strong"
            >
              <span>
                {featured ? t.pages[formatOf(tpl)].title : templateName(t, tpl.id)}
                {format === 'all' && (
                  <span className="mt-0.5 block text-xs font-normal text-muted-foreground">
                    {t[FORMATS.find((f) => f.id === templateFormat(tpl))!.labelKey]}
                  </span>
                )}
              </span>
              {tpl.id === current ? (
                <span className="flex items-center gap-1 text-xs text-brand-strong">
                  <CheckIcon className="size-4" />
                  {t.currentDesign}
                </span>
              ) : (
                <ArrowRightIcon className="size-4 text-brand" aria-hidden="true" />
              )}
            </Link>
          </li>
        ))}
      </ul>
    </section>
  )
}
