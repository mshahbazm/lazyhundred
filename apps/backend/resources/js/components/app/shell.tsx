/**
 * The dashboard frame (after LazyForm's). The sidebar sits on the grey band; each page is a white panel
 * inset beside it, with a top bar saying where you are and room at its end for a page's own actions
 * (shell-slots.tsx). On wide screens the sidebar folds to an icon rail (remembered in this browser); on
 * phones it slides in from a menu button.
 *
 * Every place opens for guests too, so the frame also has a guest's variant, which is also how a guest finds
 * the rest of LazyHundred: every place in the sidebar, each the real page (the board as it is; a page of the
 * person's own data shows its empty state and asks them to sign in), and where a signed-in person's menu sits,
 * How it works, Sign up free and Sign in. On phones the bottom bar has a Sign in tab and
 * More opens the same sidebar.
 */
import { Link, router } from '@inertiajs/react'
import {
  ArrowRightIcon,
  CheckIcon,
  ChevronRightIcon,
  ChevronsUpDownIcon,
  LanguagesIcon,
  LogInIcon,
  LogOutIcon,
  EllipsisIcon,
  InfoIcon,
  PanelLeftIcon,
} from 'lucide-react'
import { useEffect, useState, type ReactElement, type ReactNode } from 'react'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Sheet, SheetContent, SheetTitle } from '@/components/ui/sheet'
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip'
import { isLocale, LOCALE_LABELS, LOCALES, type LocaleCode, useLocale, useT } from '@/i18n'
import { useChooseLocale } from '@/lib/account'
import { cn } from '@/lib/cn'
import { followJobsLinks } from '@/lib/job-navigation'
import { pageHref, useMaybeMe, useMe, usePath, useSignInHref } from '@/lib/me'
import { Logo, LogoMark, Mascot, MascotCard } from './logo'
import { ADMIN_NAV, adminNavItemFor } from './admin-nav'
import { NAV, navItemFor, SETTINGS } from './nav'
import { ShellSpotsProvider, type Crumb } from './shell-slots'

const RAIL_KEY = 'lazyhundred.sidebar'

const ABOUT_HREF = pageHref('/about')

function savedRail(): boolean {
  try {
    return localStorage.getItem(RAIL_KEY) !== 'full'
  } catch {
    return true
  }
}

/** Full-width pages supply their own gutters. Fill pages also manage their own scrolling. */
export function AppShell({
  children,
  fill = false,
  fullWidth = false,
}: {
  children: ReactNode
  fill?: boolean
  fullWidth?: boolean
}) {
  const t = useT()
  const [open, setOpen] = useState(false)
  const [rail, setRail] = useState(savedRail)
  const toggle = () =>
    setRail((r) => {
      try {
        localStorage.setItem(RAIL_KEY, r ? 'full' : 'rail')
      } catch {
        // Storage blocked: it just won't be remembered.
      }
      return !r
    })
  const path = usePath()
  const [search, setSearch] = useState<HTMLElement | null>(null)
  const [bar, setBar] = useState<HTMLElement | null>(null)
  const [crumbs, setCrumbs] = useState<Crumb[]>([])
  // A page that fills the panel is as tall as the screen, on phones too: <main> scrolls a page that lets
  // its parts grow (the jobs list on a phone), and stays still for one that scrolls inside (the admin lists).
  // A page change closes the phone menu.
  useEffect(() => setOpen(false), [path])
  const signedIn = !!useMaybeMe()
  useEffect(() => followJobsLinks(signedIn), [signedIn])
  useAccountLocale()

  return (
    <TooltipProvider delay={150}>
      <div className={cn('flex bg-band', fill ? 'h-dvh overflow-hidden' : 'min-h-dvh md:h-dvh md:overflow-hidden')}>
        <aside
          className={cn(
            'app-sidebar hidden shrink-0 md:block',
            rail ? 'w-[4.25rem]' : 'w-64',
          )}
        >
          <Sidebar rail={rail} />
        </aside>
        <Sheet open={open} onOpenChange={setOpen}>
          <SheetContent side="left" className="w-72 bg-band p-0">
            <SheetTitle className="sr-only">{t.nav.menu}</SheetTitle>
            <Sidebar rail={false} />
          </SheetContent>
        </Sheet>
        <div className="flex min-w-0 flex-1 md:py-2 md:pr-2">
          <div className="flex min-h-0 min-w-0 flex-1 flex-col bg-background md:overflow-hidden md:rounded-2xl md:border md:shadow-card">
            <TopBar rail={rail} onToggle={toggle} searchRef={setSearch} actionsRef={setBar} pageCrumbs={crumbs} />
            <main
              className={cn(
                'min-w-0 flex-1 pb-[calc(4rem+env(safe-area-inset-bottom))] md:pb-0',
                fill ? 'flex min-h-0 flex-col overflow-y-auto md:overflow-hidden' : 'md:overflow-y-auto',
              )}
              id="main"
              scroll-region=""
            >
              <ShellSpotsProvider value={{ search, bar, setCrumbs }}>
                {fill || fullWidth ? (
                  children
                ) : (
                  <div className="mx-auto w-full max-w-6xl px-4 py-6 sm:px-8 sm:py-9">{children}</div>
                )}
              </ShellSpotsProvider>
            </main>
          </div>
        </div>
      </div>
      <BottomNav onMore={() => setOpen(true)} />
    </TooltipProvider>
  )
}

// ── Bottom bar (phones) ─────────────────────────────────────────────────────

/**
 * On phones the places used most sit at the bottom, in reach of a thumb (as in the extension); More opens the
 * full menu. A guest's last place gives way to Sign in.
 */
const BOTTOM = ['/jobs', '/applications', '/profile', '/cvs'] as const
const GUEST_BOTTOM = ['/jobs', '/applications', '/profile'] as const

function BottomNav({ onMore }: { onMore: () => void }) {
  const t = useT()
  const path = usePath()
  const guest = !useMaybeMe()
  const signIn = useSignInHref()
  const current = adminNavItemFor(path) ? null : navItemFor(path).to
  const bottom: readonly string[] = guest ? GUEST_BOTTOM : BOTTOM
  const items = NAV.filter((item) => bottom.includes(item.to))
  const tab =
    'flex min-w-0 flex-1 flex-col items-center justify-center gap-1 text-[0.6875rem] font-medium transition-colors outline-none focus-visible:bg-muted'
  return (
    <nav
      aria-label={t.nav.menu}
      className="fixed inset-x-0 bottom-0 z-40 flex h-[calc(4rem+env(safe-area-inset-bottom))] border-t bg-background/95 pb-[env(safe-area-inset-bottom)] backdrop-blur md:hidden"
    >
      {items.map((item) => {
        const here = item.to === current
        return (
          <Link
            key={item.to}
            href={pageHref(item.to)}
            aria-current={here ? 'page' : undefined}
            className={cn(tab, here ? 'text-brand-strong' : 'text-muted-foreground')}
          >
            <item.icon className="size-5" aria-hidden="true" />
            <span className="truncate">{t.nav[item.label]}</span>
          </Link>
        )
      })}
      {guest && (
        <a href={signIn} className={cn(tab, 'text-brand-strong')}>
          <LogInIcon className="size-5" aria-hidden="true" />
          <span className="truncate">{t.nav.signIn}</span>
        </a>
      )}
      <button
        type="button"
        onClick={onMore}
        className={cn(tab, current && !bottom.includes(current) ? 'text-brand-strong' : 'text-muted-foreground')}
      >
        <EllipsisIcon className="size-5" aria-hidden="true" />
        <span>{t.nav.more}</span>
      </button>
    </nav>
  )
}

/** The language saved on the account wins (it follows the person between computers); a guest keeps this browser's. */
function useAccountLocale() {
  const saved = useMaybeMe()?.locale
  const { locale, setLocale } = useLocale()
  useEffect(() => {
    // If its words can't load (even after a reload for a new build), stay in the current language.
    if (isLocale(saved) && saved !== locale) setLocale(saved).catch(() => undefined)
    // Only when the account's choice changes; a switch here saves it there too.
  }, [saved])
}

/** Where the logo leads: the dashboard's home, or for a guest the job board. */
function useHome(): string {
  return pageHref(useMaybeMe() ? '/' : '/jobs')
}

// ── Top bar ─────────────────────────────────────────────────────────────────

function TopBar({
  rail,
  onToggle,
  searchRef,
  actionsRef,
  pageCrumbs,
}: {
  rail: boolean
  onToggle: () => void
  searchRef: (el: HTMLElement | null) => void
  actionsRef: (el: HTMLElement | null) => void
  /** The page's own levels after its section (ShellCrumbs). */
  pageCrumbs: Crumb[]
}) {
  const t = useT()
  const path = usePath()
  const here = navItemFor(path)
  const me = useMaybeMe()
  const home = useHome()
  // Only staff are in the admin area; anyone else on an /admin address sees "not found".
  const adminHere = me?.isAdmin ? adminNavItemFor(path) : undefined
  // The section you're in, then the page's own levels (a job's title), the section linking back to its list.
  // In the admin area: Admin, then its section.
  const crumbs: Crumb[] = adminHere
    ? adminHere.to === '/admin' && path === '/admin'
      ? [{ label: t.admin.nav.section }]
      : [
          { label: t.admin.nav.section, to: '/admin' },
          { label: t.admin.nav[adminHere.label], to: path === adminHere.to ? undefined : adminHere.to },
        ]
    : [{ label: t.nav[here.label], to: pageCrumbs.length ? here.to : undefined }, ...pageCrumbs]
  return (
    <header className="sticky top-0 z-30 flex shrink-0 flex-wrap items-center gap-x-2 border-b bg-background/90 px-3 backdrop-blur sm:px-4">
      <div className="flex h-13 min-w-0 flex-1 items-center gap-2">
        <Link href={home} className="ml-1 md:hidden" aria-label={t.common.appName}>
          <LogoMark className="size-6" />
        </Link>
        <Button
          variant="ghost"
          size="icon-sm"
          className="hidden text-muted-foreground md:inline-flex"
          aria-label={rail ? t.nav.expand : t.nav.collapse}
          aria-pressed={rail}
          onClick={onToggle}
        >
          <PanelLeftIcon />
        </Button>
        <span className="mx-1 hidden h-4 w-px bg-border md:block" aria-hidden="true" />
        <nav aria-label={t.nav.breadcrumb} className="min-w-0 flex-1">
          <ol className="flex min-w-0 items-center gap-1 text-sm">
            {crumbs.map((c, i) => {
              const last = i === crumbs.length - 1
              return (
                <li key={i} className={cn('flex min-w-0 items-center gap-1', !last && 'hidden sm:flex')}>
                  {i > 0 && (
                    <ChevronRightIcon className="size-3.5 shrink-0 text-muted-foreground/60" aria-hidden="true" />
                  )}
                  {last || !c.to ? (
                    <span
                      className={cn('truncate', last ? 'font-medium' : 'text-muted-foreground')}
                      aria-current={last ? 'page' : undefined}
                    >
                      {c.label}
                    </span>
                  ) : (
                    <Link
                      href={pageHref(c.to)}
                      className="truncate text-muted-foreground transition-colors hover:text-foreground"
                    >
                      {c.label}
                    </Link>
                  )}
                </li>
              )
            })}
          </ol>
        </nav>
      </div>
      <div
        ref={searchRef}
        className="peer order-last min-w-0 basis-full pb-3 empty:hidden xl:order-none xl:mx-4 xl:max-w-4xl xl:flex-[6] xl:py-2.5"
      />
      <div className="flex items-center justify-end gap-2 xl:peer-[:not(:empty)]:flex-1">
        <div ref={actionsRef} className="flex shrink-0 items-center gap-2" />
        {/* A guest's way in is at the foot of the sidebar (on phones: the bottom bar, and More). */}
        {!me && <GuestLanguage />}
      </div>
    </header>
  )
}

// ── Sidebar ─────────────────────────────────────────────────────────────────

/** In the icon rail every control names itself in a tooltip. */
function Hint({ rail, label, children }: { rail: boolean; label: string; children: ReactElement }) {
  // Keep the same links mounted so the icon and row can resize together.
  return (
    <Tooltip disabled={!rail}>
      <TooltipTrigger render={children} />
      <TooltipContent side="right" sideOffset={10}>
        {label}
      </TooltipContent>
    </Tooltip>
  )
}

function Sidebar({ rail }: { rail: boolean }) {
  const t = useT()
  const path = usePath()
  const adminCurrent = adminNavItemFor(path)
  const current = adminCurrent ? null : navItemFor(path)
  const me = useMaybeMe()
  const home = useHome()
  return (
    <nav
      className={cn(
        'flex h-full flex-col gap-5 overflow-x-hidden overflow-y-auto py-3 [scrollbar-width:none]',
        rail ? 'px-2.5' : 'px-3',
      )}
      aria-label={t.nav.menu}
    >
      <Link
        href={home}
        className={cn('flex h-9 items-center rounded-md focus-ring', rail ? 'w-12 justify-center' : 'px-1.5')}
        aria-label={t.common.appName}
      >
        {rail ? <LogoMark /> : <Logo />}
      </Link>

      <ul className={cn('sidebar-links flex flex-col', rail ? 'gap-1.5' : 'gap-0.5')}>
        {NAV.filter((item) => item.to !== '/pro' || !me || me.plan === 'free').map((item) => {
          const label = t.nav[item.label]
          const active = item.to === current?.to
          return (
            <li key={item.to}>
              <Hint rail={rail} label={label}>
                <Link
                  href={pageHref(item.to)}
                  aria-label={rail ? label : undefined}
                  aria-current={active ? 'page' : undefined}
                  className={cn(
                    PLACE,
                    rail ? RAIL_ITEM : 'px-2.5',
                    active
                      ? 'bg-background font-semibold text-foreground shadow-[0_1px_2px_rgb(10_22_51/0.06),0_0_0_1px_rgb(10_22_51/0.04)] [&_svg]:text-brand'
                      : 'font-medium [&_svg]:text-muted-foreground',
                  )}
                >
                  <item.icon />
                  <span aria-hidden={rail} className="flex-1 truncate aria-hidden:opacity-0">
                    {label}
                  </span>
                </Link>
              </Hint>
            </li>
          )
        })}
      </ul>

      {me?.isAdmin && <AdminNav rail={rail} current={adminCurrent} />}

      <div className="mt-auto">
        {rail && (!me || me.plan === 'free') && current?.to !== '/pro' && <RailOffer />}
        {!rail && me?.plan === 'free' && current?.to !== '/pro' && (
          <div className="mb-3">
            <MascotCard mood="excited">
              <p className="px-1 text-[0.9375rem] leading-snug font-semibold text-balance">{t.support.fresh}</p>
              <Link
                href={pageHref('/pro')}
                className={buttonVariants({ variant: 'brand', size: 'lg', className: 'mt-3 w-full' })}
              >
                {t.nav.support}
                <ArrowRightIcon aria-hidden="true" />
              </Link>
            </MascotCard>
          </div>
        )}
        {me ? <UserMenu rail={rail} /> : <GuestFoot rail={rail} applying={current?.to === '/applications'} />}
      </div>
    </nav>
  )
}

/** The label and destination stay the same while the two faces alternate. */
function RailOffer() {
  const t = useT()
  return (
    <Hint rail label={t.nav.support}>
      <Link
        href={pageHref('/pro')}
        aria-label={t.nav.support}
        className="rail-offer group relative mb-3 block size-12 rounded-xl focus-ring"
      >
        <span aria-hidden="true" className="pointer-events-none absolute -inset-2 grid overflow-clip">
          <span className="col-start-1 row-start-1 grid place-items-center motion-reduce:hidden">
            <Mascot mood="winkRail" className="size-10" />
          </span>
          <span className="col-start-1 row-start-1 grid place-items-center">
            <span className="grid size-12 place-items-center rounded-xl border border-brand/20 bg-brand-soft text-center text-[0.6875rem] leading-tight font-bold text-balance text-brand-strong transition-colors group-hover:border-brand/50">
              {t.nav.support}
            </span>
          </span>
        </span>
      </Link>
    </Hint>
  )
}

// Center a 22px icon in the 48px row without switching flex alignment mid-transition.
const RAIL_ITEM = 'h-11 gap-0 px-3.25 [&_svg]:size-5.5'

/** A place in the sidebar: a quiet row that lights up on hover. */
const PLACE =
  'group flex h-9 items-center gap-2.5 rounded-lg text-sm text-nav-label transition-colors outline-none hover:bg-background/70 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring [&_svg]:size-4 [&_svg]:shrink-0'

/**
 * Where a signed-in person's menu sits, a guest gets the way in. Signing in makes the account the first
 * time, so Sign up and Sign in go to the same place, and both come back to this page.
 */
function GuestFoot({ rail, applying }: { rail: boolean; applying: boolean }) {
  const t = useT()
  const signIn = useSignInHref()
  const path = usePath()
  if (rail) {
    return (
      <div className="flex w-12 flex-col items-center gap-1.5">
        <Hint rail label={t.nav.howItWorks}>
          <Link href={ABOUT_HREF} aria-label={t.nav.howItWorks} className={cn(PLACE, RAIL_ITEM, 'w-full')}>
            <InfoIcon />
          </Link>
        </Hint>
        <Hint rail label={t.nav.signIn}>
          <a
            href={signIn}
            aria-label={t.nav.signIn}
            className={cn(buttonVariants({ size: 'icon-lg' }), 'bg-black text-white hover:bg-black/80')}
          >
            <LogInIcon className="size-5.5" />
          </a>
        </Hint>
      </div>
    )
  }
  return (
    <MascotCard>
      <p className="px-1 text-[0.9375rem] leading-snug font-semibold text-balance">
        {applying ? t.nav.applyHelp : t.nav.matchHelp}
      </p>
      {path !== '/about' && (
        <Link
          href={ABOUT_HREF}
          className="mt-1 inline-flex min-h-7 items-center gap-1 rounded-md text-xs font-medium text-brand-strong hover:underline focus-ring"
        >
          {t.nav.howItWorks}
          <ArrowRightIcon className="size-3.5" aria-hidden="true" />
        </Link>
      )}
      <div className="mt-3 grid gap-2">
        <a href={signIn} className={buttonVariants({ variant: 'brand', size: 'lg' })}>
          {t.nav.signUp}
        </a>
        <a
          href={signIn}
          className={cn(
            buttonVariants({ variant: 'outline', size: 'lg' }),
            'border-brand/20 text-brand-strong hover:bg-brand-wash hover:text-brand-strong',
          )}
        >
          {t.nav.signIn}
        </a>
      </div>
    </MascotCard>
  )
}

/** Staff's places: their own group under a rule, so they never read as part of the person's own. */
function AdminNav({ rail, current }: { rail: boolean; current: (typeof ADMIN_NAV)[number] | null }) {
  const t = useT()
  return (
    <div className="space-y-1.5 border-t border-foreground/8 pt-4">
      {!rail && (
        <p className="flex items-center gap-1.5 px-2.5 text-xs font-medium text-muted-foreground">
          {t.admin.nav.section}
        </p>
      )}
      <ul className={cn('sidebar-links flex flex-col', rail ? 'gap-1.5' : 'gap-0.5')}>
        {ADMIN_NAV.map((item) => {
          const label = t.admin.nav[item.label]
          const active = item === current
          return (
            <li key={item.to}>
              <Hint rail={rail} label={label}>
                <Link
                  href={pageHref(item.to)}
                  aria-label={rail ? label : undefined}
                  aria-current={active ? 'page' : undefined}
                  className={cn(
                    'group flex h-8 items-center gap-2.5 rounded-lg text-sm text-muted-foreground transition-colors outline-none hover:bg-background/70 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring [&_svg]:size-4 [&_svg]:shrink-0',
                    rail ? RAIL_ITEM : 'px-2.5',
                    active &&
                      'bg-ink-panel font-medium text-primary-foreground hover:bg-ink-panel hover:text-primary-foreground',
                  )}
                >
                  <item.icon />
                  <span aria-hidden={rail} className="flex-1 truncate aria-hidden:opacity-0">
                    {label}
                  </span>
                </Link>
              </Hint>
            </li>
          )
        })}
      </ul>
    </div>
  )
}

function UserMenu({ rail }: { rail: boolean }) {
  const t = useT()
  const me = useMe()
  const { locale } = useLocale()
  const chooseLocale = useChooseLocale()
  const signOut = () => router.post(pageHref('/sign-out'))
  const name = me.name || me.email

  return (
    <DropdownMenu>
      <Hint rail={rail} label={me.email}>
        <DropdownMenuTrigger
          render={
            <button
              type="button"
              aria-label={t.nav.accountMenu}
              className={cn(
                'flex w-full items-center gap-2.5 rounded-lg p-1.5 text-left transition-colors outline-none hover:bg-background/70 focus-visible:ring-2 focus-visible:ring-ring aria-expanded:bg-background/70',
                rail && 'justify-center',
              )}
            />
          }
        >
          <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-ink-panel text-xs font-semibold text-primary-foreground uppercase">
            {name.slice(0, 1)}
          </span>
          {!rail && (
            <>
              <span className="min-w-0 flex-1 leading-tight">
                <span className="block truncate text-sm font-medium">{me.name || t.nav.you}</span>
                <span className="block truncate text-xs text-muted-foreground">{me.email}</span>
              </span>
              <ChevronsUpDownIcon className="size-3.5 shrink-0 text-muted-foreground" />
            </>
          )}
        </DropdownMenuTrigger>
      </Hint>
      <DropdownMenuContent side={rail ? 'right' : 'top'} align="start" className="w-60">
        {/* Base UI throws when a group label is rendered outside a group. */}
        <DropdownMenuGroup>
          <DropdownMenuLabel className="truncate">{me.email}</DropdownMenuLabel>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem onClick={() => router.visit(pageHref(SETTINGS.to))}>
          <SETTINGS.icon />
          {t.nav[SETTINGS.label]}
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => router.visit(ABOUT_HREF)}>
          <InfoIcon />
          {t.nav.howItWorks}
        </DropdownMenuItem>
        <DropdownMenuSub>
          <DropdownMenuSubTrigger>
            <LanguagesIcon />
            <span className="flex-1">{t.nav.language}</span>
            <span className="text-xs text-muted-foreground">{LOCALE_LABELS[locale]}</span>
          </DropdownMenuSubTrigger>
          <DropdownMenuSubContent className="w-44">
            <LocaleItems choose={(code) => void chooseLocale(code)} />
          </DropdownMenuSubContent>
        </DropdownMenuSub>
        <DropdownMenuSeparator />
        <DropdownMenuItem onClick={signOut}>
          <LogOutIcon />
          {t.nav.signOut}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

/** The languages to choose from, the one in use ticked. */
function LocaleItems({ choose }: { choose: (code: LocaleCode) => void }) {
  const { locale } = useLocale()
  return LOCALES.map((code) => (
    <DropdownMenuItem key={code} lang={code} onClick={() => choose(code)}>
      <span className="flex-1">{LOCALE_LABELS[code]}</span>
      {code === locale && <CheckIcon className="text-brand" />}
    </DropdownMenuItem>
  ))
}

/** A guest's language, kept in this browser (there is no account to keep it on). */
function GuestLanguage() {
  const t = useT()
  const { setLocale } = useLocale()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant="ghost" size="icon-sm" aria-label={t.nav.language} className="text-muted-foreground" />}
      >
        <LanguagesIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-44">
        <LocaleItems choose={(code) => void setLocale(code)} />
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
