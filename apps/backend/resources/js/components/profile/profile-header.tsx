import { ArrowUpRightIcon, CameraIcon, PencilIcon, UserRoundIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { useLocale, useT } from '@/i18n'
import { countryList } from '@/lib/places'
import type { Profile } from '@/types/profile'

// CV imports often leave off the scheme. Anything other than a web address stays plain text.
function webAddress(value: string) {
  const raw = value.trim()
  try {
    if (/^[a-z][a-z0-9+.-]*:/i.test(raw) && !/^https?:\/\//i.test(raw)) return
    const url = new URL(/^https?:\/\//i.test(raw) ? raw : 'https://' + raw)
    if (!url.hostname.includes('.') || url.username || url.password) return
    return url
  } catch {
    return
  }
}

export function ProfileLink({ value, children }: { value: string; children?: ReactNode }) {
  const url = webAddress(value)
  const label = children ?? value.replace(/^https?:\/\/(www\.)?/i, '').replace(/\/$/, '')
  if (!url) return children ?? value
  return (
    <a
      href={url.href}
      target="_blank"
      rel="noopener noreferrer"
      className="rounded underline-offset-4 hover:underline focus-ring"
    >
      {label}
      <ArrowUpRightIcon aria-hidden="true" className="ml-0.5 inline size-3.5 align-text-top" />
    </a>
  )
}

export function ProfileHeader({ p, edit }: { p: Profile; edit: () => void }) {
  const t = useT().profile
  const { locale } = useLocale()
  const id = p.identity
  const names = [id.firstName, id.lastName].filter(Boolean)
  const initials = names.map((v) => v.trim()[0]).join('')
  const country = countryList(locale).find((c) => c.code === id.country)?.name ?? id.country
  const location = id.location || [id.city, country].filter(Boolean).join(', ')
  const featured = p.links.website || p.links.portfolio || p.links.linkedin || p.links.github
  const site = featured && webAddress(featured)
  return (
    <header className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-3 gap-y-3 @lg:gap-x-6 @lg:gap-y-1.5">
      <button
        type="button"
        onClick={edit}
        aria-label={id.photo ? t.changePhoto : t.addPhoto}
        className="group relative grid size-16 place-items-center rounded-full bg-brand-soft text-xl font-medium text-brand-strong focus-ring @lg:row-span-2 @lg:size-24 @lg:text-3xl"
      >
        {id.photo ? (
          <img src={id.photo} alt="" className="absolute inset-0 size-full rounded-full object-cover" />
        ) : initials ? (
          <span className="uppercase">{initials}</span>
        ) : (
          <UserRoundIcon className="size-8" />
        )}
        <span className="absolute right-0 bottom-0 grid size-6 place-items-center rounded-full border bg-background text-muted-foreground shadow-xs transition-colors group-hover:text-brand-strong @lg:size-7">
          <CameraIcon className="size-3.5" />
        </span>
      </button>
      <div className="min-w-0">
        <div className="flex flex-wrap items-baseline gap-x-2.5">
          <h1 className="text-2xl leading-tight font-semibold tracking-tight @lg:text-[1.75rem]">
            {names.join(' ') || t.title}
          </h1>
          {id.pronouns && <span className="text-sm text-muted-foreground">{id.pronouns}</span>}
        </div>
        {(p.headline || location) && (
          <p className="mt-1 leading-snug text-muted-foreground">
            {[p.headline, location].filter(Boolean).join(' · ')}
          </p>
        )}
      </div>
      {(site || id.email || id.phone) && (
        <div className="col-span-full row-start-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground @lg:col-start-2">
          {site && (
            <span className="rounded-full bg-tint px-2.5 py-0.5 text-foreground">
              <ProfileLink value={site.href}>{site.hostname.replace(/^www\./i, '')}</ProfileLink>
            </span>
          )}
          {(id.email || id.phone) && (
            <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
              {id.email && <span>{id.email}</span>}
              {id.phone && <span>{id.phone}</span>}
            </span>
          )}
        </div>
      )}
      <Button
        variant="outline"
        className="col-start-3 row-start-1 size-9 self-start @lg:mt-1 @xl:h-8 @xl:w-auto"
        onClick={edit}
        aria-label={t.editProfile}
      >
        <PencilIcon className="size-3.5" />
        <span className="hidden @xl:inline">{t.editProfile}</span>
      </Button>
    </header>
  )
}
