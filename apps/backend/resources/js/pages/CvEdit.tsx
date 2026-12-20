/**
 * A generated CV in the shared editor (@lazyhundred/cv-editor, the extension's too): its blocks beside the
 * real PDF. Saving stores the profile first when a shared fact changed (a name, a job title, a date), then
 * draws the CV and stores the PDF with its content, so the file always matches what was edited.
 */
import { Link, router } from '@inertiajs/react'
import { CvEditor, editorText } from '@lazyhundred/cv-editor'
import { normalizeProfile } from '@lazyhundred/shared/profile'
import { ArrowLeftIcon, PaletteIcon } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef } from 'react'
import { flash } from '@/components/app/flash'
import { ShellCrumbs } from '@/components/app/shell-slots'
import { type CvContent, drawAndStore } from '@/components/cvs/draw'
import { Button } from '@/components/ui/button'
import { useLocale, useT } from '@/i18n'
import { errorMessage, useAction } from '@/lib/actions'
import { pageHref } from '@/lib/me'
import type { Resume, SavedProfile } from '@/types/account'

export default function CvEdit({
  resume,
  profile: saved,
  content,
}: {
  resume: Resume
  profile: SavedProfile
  content: CvContent
}) {
  const t = useT()
  const { locale } = useLocale()
  const profile = useMemo(() => normalizeProfile(saved.data), [saved])
  const label = resume.label || t.cvs.untitled
  const saveProfile = useAction((input: { data: Record<string, unknown>; version: number }) => ({
    method: 'put' as const,
    url: '/profile',
    data: input,
  }))

  // A CV just built has content and no PDF yet: draw it once, so it can be downloaded and sent.
  const drawn = useRef(resume.hasFile)
  useEffect(() => {
    if (drawn.current) return
    drawn.current = true
    drawAndStore(resume.id, profile, resume.label, content, resume.templateId).catch((e: unknown) =>
      flash(errorMessage(t, e), { failed: true }),
    )
  }, [resume, profile, content, t])

  // Leaving by a link with unsaved changes asks first; the editor itself guards closing the tab.
  const dirty = useRef(false)
  const onDirtyChange = useCallback((value: boolean) => {
    dirty.current = value
  }, [])
  useEffect(
    () =>
      router.on('before', (event) => {
        if (dirty.current && event.detail.visit.method === 'get') return window.confirm(editorText(locale).leave)
      }),
    [locale],
  )

  return (
    <div className="mx-auto max-w-6xl">
      <ShellCrumbs crumbs={[{ label: t.cvs.title, to: '/cvs' }, { label }]} />
      <CvEditor
        profile={profile}
        content={content}
        templateId={resume.templateId}
        locale={locale}
        onDirtyChange={onDirtyChange}
        onSave={async (next) => {
          try {
            if (next.profile) {
              const data = JSON.parse(JSON.stringify({ ...saved.data, ...next.profile })) as Record<string, unknown>
              await saveProfile.mutateAsync({ data, version: saved.version })
            }
            await drawAndStore(resume.id, next.profile ?? profile, resume.label, next.content, resume.templateId)
            flash(t.cvs.contentsSaved)
          } catch (e) {
            flash(errorMessage(t, e), { failed: true })
            throw e
          }
        }}
        title={
          <div className="flex min-w-0 items-center gap-2">
            <Link
              href={pageHref('/cvs')}
              aria-label={t.cvs.title}
              className="grid size-8 shrink-0 place-items-center rounded-lg text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              <ArrowLeftIcon className="size-4" />
            </Link>
            <h1 className="truncate text-lg font-semibold">{label}</h1>
          </div>
        }
        actions={
          <Button
            variant="outline"
            size="sm"
            render={<Link href={pageHref(`/cvs/${resume.id}/design`)} />}
            nativeButton={false}
          >
            <PaletteIcon />
            <span className="hidden sm:inline">{t.cvs.changeDesign}</span>
          </Button>
        }
        footer={
          <Link
            href={pageHref('/profile')}
            className="font-medium text-brand-strong underline-offset-4 hover:underline"
          >
            {t.nav.profile}
          </Link>
        }
      />
    </div>
  )
}
