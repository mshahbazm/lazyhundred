/**
 * /app/cvs: the person's CVs, the same list the extension shows. Upload a PDF, or make one: from the profile,
 * or tailored for a job by our AI (components/cvs). Pick a generated CV's design, edit what it shows, preview,
 * download, rename, make one the default, delete. The server owns a generated CV's content; this page draws its
 * PDF with the shared templates (@lazyhundred/cv) the first time it sees one without a file (made here, in
 * the extension's absence, or by the person's AI app through the MCP) and stores it. An uploaded CV is read
 * into the profile (components/app/cv.tsx); while we read or write one, the list asks again every few seconds.
 */
import { Link, router } from '@inertiajs/react'
import { normalizeProfile, type Profile } from '@lazyhundred/shared/profile'
import {
  DownloadIcon,
  EyeIcon,
  FileTextIcon,
  MoreHorizontalIcon,
  PaletteIcon,
  PencilIcon,
  PlusIcon,
  SquarePenIcon,
  StarIcon,
  Trash2Icon,
  UploadIcon,
} from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Confirm } from '@/components/app/confirm'
import { CvReadBadge, CvReadNote, cvFileProblem, useCvUpload } from '@/components/app/cv'
import { Flash, flash } from '@/components/app/flash'
import { Mascot } from '@/components/app/logo'
import { InlineError, PageHeader, Spinner } from '@/components/app/page'
import { type CvContent, drawAndStore, drawCv, pagesOf } from '@/components/cvs/draw'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { useLocale, useT } from '@/i18n'
import { errorMessage, useAction } from '@/lib/actions'
import { shortDate } from '@/lib/format'
import { pageHref } from '@/lib/me'
import { useReloadWhile } from '@/lib/reload'
import type { Resume } from '@/types/account'

/** Renames a CV or makes it the default. */
const useUpdateResume = () =>
  useAction((input: { id: string; label?: string; isDefault?: boolean }) => {
    const { id, ...data } = input
    return { method: 'patch' as const, url: `/cvs/${id}`, data }
  })

function sizeLabel(locale: string, bytes: number | null): string {
  if (!bytes) return ''
  const kb = Math.max(1, bytes / 1024)
  const [value, unit] = kb < 1024 ? [kb, 'kilobyte'] : [kb / 1024, 'megabyte']
  return new Intl.NumberFormat(locale, { style: 'unit', unit, maximumFractionDigits: kb < 1024 ? 0 : 1 }).format(value)
}

type Props = {
  resumes: Resume[]
  contents: Record<string, CvContent>
  profile: Record<string, unknown> | null
}

type Drawing = { profile: Profile | null; content: CvContent | undefined }

export default function CvsPage({ resumes, contents, profile: saved }: Props) {
  const t = useT()
  const upload = useCvUpload()
  const input = useRef<HTMLInputElement>(null)
  const profile = useMemo(() => (saved ? normalizeProfile(saved) : null), [saved])
  useReloadWhile(
    resumes.some((r) => r.status === 'learning' || r.status === 'writing'),
    ['resumes', 'contents'],
  )
  // A generated CV whose content is here but whose PDF isn't (just made, or prepared by the person's AI app):
  // draw it and store it, one at a time. One that failed waits for the row's Try again.
  const [drawing, setDrawing] = useState<string | null>(null)
  const [failed, setFailed] = useState<Set<string>>(() => new Set())
  const undrawn = resumes.filter(
    (r) => r.source === 'generated' && !r.hasFile && r.status === null && contents[r.id] && !failed.has(r.id),
  )
  const nextUp = undrawn[0]
  useEffect(() => {
    if (!profile || drawing || !nextUp) return
    const cv = nextUp
    setDrawing(cv.id)
    drawAndStore(cv.id, profile, cv.label, contents[cv.id], cv.templateId)
      .then(
        () => flash(t.cvs.ready(cv.label || t.cvs.untitled)),
        (e: unknown) => {
          setFailed((f) => new Set(f).add(cv.id))
          flash(errorMessage(t, e), { failed: true })
        },
      )
      .finally(() => setDrawing(null))
  }, [profile, drawing, nextUp, contents, t])

  const pick = async (file: File) => {
    const problem = cvFileProblem(file)
    if (problem) return flash(t.errors[problem], { failed: true })
    try {
      // The first CV is the default, as in the extension.
      const { label } = await upload.upload(file, resumes.length === 0)
      flash(t.cvs.uploaded(label))
    } catch (e) {
      flash(errorMessage(t, e), { failed: true })
    }
  }

  const uploadButton = (
    <Button variant="outline" onClick={() => input.current?.click()} disabled={upload.isPending}>
      {upload.isPending ? <Spinner /> : <UploadIcon />}
      {t.cvs.upload}
    </Button>
  )
  const newButton = (
    <Button render={<Link href={pageHref('/cvs/new')} />} nativeButton={false}>
      <PlusIcon />
      {t.cvs.newCv}
    </Button>
  )

  return (
    <>
      <PageHeader
        title={t.cvs.title}
        description={t.cvs.description}
        actions={
          <>
            {uploadButton}
            {newButton}
          </>
        }
      />
      <input
        ref={input}
        type="file"
        accept="application/pdf,.pdf"
        className="hidden"
        onChange={(e) => {
          const file = e.target.files?.[0]
          e.target.value = ''
          if (file) void pick(file)
        }}
      />
      <ul className="divide-y overflow-hidden rounded-2xl border bg-card">
        {resumes.map((r) => (
          <CvRow
            key={r.id}
            resume={r}
            drawing={drawing === r.id}
            drawFailed={failed.has(r.id)}
            retry={() =>
              setFailed((f) => {
                const next = new Set(f)
                next.delete(r.id)
                return next
              })
            }
            rebuilt={resumes.find((x) => x.rebuiltFrom === r.id && x.status === null && !!contents[x.id])}
            {...{ profile, content: contents[r.id] }}
          />
        ))}
      </ul>
      <Flash />
    </>
  )
}

function CvRow({
  resume: r,
  profile,
  content,
  drawing,
  drawFailed,
  retry,
  rebuilt,
}: {
  resume: Resume
  drawing: boolean
  drawFailed: boolean
  retry: () => void
  /** For an upload: the CV built from it in one of our designs, which its Edit opens. */
  rebuilt?: Resume
} & Drawing) {
  const t = useT()
  const { locale } = useLocale()
  const update = useUpdateResume()
  const remove = useAction((id: string) => ({ method: 'delete' as const, url: `/cvs/${id}` }))
  const [renaming, setRenaming] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [previewing, setPreviewing] = useState(
    () => typeof window !== 'undefined' && new URLSearchParams(window.location.search).get('preview') === r.id,
  )
  const label = r.label || t.cvs.untitled
  // What only a written, generated CV offers: its design and contents are ours to draw again.
  const drawable = r.source === 'generated' && r.status === null && !!content && !!profile

  const makeDefault = () =>
    update.mutate(
      { id: r.id, isDefault: true },
      {
        onSuccess: () => flash(t.cvs.madeDefault(label)),
        onError: (e) => flash(errorMessage(t, e), { failed: true }),
      },
    )

  const meta = [r.fileName, sizeLabel(locale, r.sizeBytes), t.cvs.added(shortDate(locale, r.createdAt))]
    .filter(Boolean)
    .join(', ')

  return (
    <li className="flex items-start gap-4 px-5 py-4">
      <span className="grid size-9 shrink-0 place-items-center rounded-lg bg-tint text-muted-foreground">
        <FileTextIcon className="size-4" aria-hidden="true" />
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <span className="truncate font-medium">{label}</span>
          {r.source === 'uploaded' && <CvReadBadge status={r.status} />}
          {r.isDefault && <Badge className="border-transparent bg-brand-soft text-brand-strong">{t.cvs.default}</Badge>}
          {r.source === 'generated' && (
            <Badge className="border-transparent bg-tint text-muted-foreground">
              {r.jobId || r.status === 'writing' || content?.gaps ? t.cvs.generated : t.cvs.fromProfileBadge}
            </Badge>
          )}
        </div>
        <p className="truncate text-sm text-muted-foreground">{meta}</p>
        {r.source === 'uploaded' ? (
          <CvReadNote id={r.id} status={r.status} added={r.added} />
        ) : r.status === 'writing' ? (
          <p className="flex items-center gap-1.5 text-sm text-muted-foreground">
            <Spinner />
            {t.cvs.writing}
          </p>
        ) : r.status === 'failed' ? (
          <p className="text-sm text-warning">{t.cvs.writeFailed}</p>
        ) : drawing ? (
          <p className="flex items-center gap-1.5 text-sm text-muted-foreground">
            <Spinner />
            {t.cvs.drawing}
          </p>
        ) : drawFailed && !r.hasFile ? (
          <p className="text-sm text-warning">
            {t.cvs.drawFailed}{' '}
            <button type="button" className="font-medium underline-offset-4 hover:underline" onClick={retry}>
              {t.cvs.tryAgain}
            </button>
          </p>
        ) : null}
        {!!content?.gaps?.length && (
          <p className="text-sm text-muted-foreground">{t.cvs.gaps(content.gaps.join(', '))}</p>
        )}
        {r.tags.length > 0 && (
          <div className="mt-1.5 flex flex-wrap gap-1">
            {r.tags.slice(0, 4).map((tag) => (
              <span key={tag} className="rounded-md bg-tint px-1.5 py-0.5 text-xs text-muted-foreground">
                {tag}
              </span>
            ))}
          </div>
        )}
      </div>
      {drawable ? (
        <Button variant="outline" size="sm" render={<Link href={pageHref(`/cvs/${r.id}/edit`)} />} nativeButton={false}>
          <SquarePenIcon />
          <span className="hidden sm:inline">{t.cvs.editContents}</span>
        </Button>
      ) : (
        r.source === 'uploaded' &&
        r.status === 'done' && (
          // What we read is in the profile: built again in one of our designs, every line can change.
          // Once built, Edit opens that CV in the design it was given.
          <Button
            variant="outline"
            size="sm"
            render={<Link href={pageHref(rebuilt ? `/cvs/${rebuilt.id}/edit` : `/cvs/new?edit=upload&from=${r.id}`)} />}
            nativeButton={false}
          >
            <SquarePenIcon />
            <span className="hidden sm:inline">{rebuilt ? t.cvs.editContents : t.cvs.editUpload}</span>
          </Button>
        )
      )}
      {r.hasFile && (
        // The server sends the browser on to a short-lived link to the file.
        <Button
          variant="outline"
          size="sm"
          render={<a href={pageHref(`/cvs/${r.id}/file`)} target="_blank" rel="noreferrer" />}
          nativeButton={false}
        >
          <DownloadIcon />
          <span className="hidden sm:inline">{t.cvs.download}</span>
        </Button>
      )}
      <DropdownMenu>
        <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={t.cvs.more(label)} />}>
          <MoreHorizontalIcon />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-52">
          {drawable && (
            <>
              <DropdownMenuItem onClick={() => setPreviewing(true)}>
                <EyeIcon />
                {t.cvs.preview}
              </DropdownMenuItem>
              <DropdownMenuItem onClick={() => router.visit(pageHref(`/cvs/${r.id}/design`))}>
                <PaletteIcon />
                {t.cvs.changeDesign}
              </DropdownMenuItem>
              <DropdownMenuItem onClick={() => router.visit(pageHref(`/cvs/${r.id}/edit`))}>
                <SquarePenIcon />
                {t.cvs.editContents}
              </DropdownMenuItem>
              <DropdownMenuSeparator />
            </>
          )}
          <DropdownMenuItem onClick={() => setRenaming(true)}>
            <PencilIcon />
            {t.cvs.rename}
          </DropdownMenuItem>
          {!r.isDefault && r.hasFile && (
            <DropdownMenuItem onClick={makeDefault}>
              <StarIcon />
              {t.cvs.makeDefault}
            </DropdownMenuItem>
          )}
          <DropdownMenuSeparator />
          <DropdownMenuItem variant="destructive" onClick={() => setDeleting(true)}>
            <Trash2Icon />
            {t.cvs.delete}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <RenameDialog resume={r} open={renaming} onOpenChange={setRenaming} />
      {drawable && (
        <PreviewDialog open={previewing} onOpenChange={setPreviewing} resume={r} profile={profile} content={content} />
      )}
      <Confirm
        open={deleting}
        onOpenChange={setDeleting}
        title={t.cvs.deleteTitle}
        description={t.cvs.deleteBody(label)}
        confirm={t.cvs.delete}
        onConfirm={async () => {
          await remove.mutateAsync(r.id)
          flash(t.cvs.deleted)
        }}
      />
    </li>
  )
}

/** The CV's pages, drawn from its content: exactly what was stored. */
function PreviewDialog({
  open,
  onOpenChange,
  resume,
  profile,
  content,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  resume: Resume
  profile: Profile
  content: CvContent
}) {
  const t = useT()
  const [pages, setPages] = useState<string[] | null>(null)
  const [error, setError] = useState<unknown>(null)
  useEffect(() => {
    if (!open) return
    let alive = true
    setPages(null)
    setError(null)
    drawCv(profile, content, resume.templateId)
      .then((pdf) => pagesOf(pdf, 1100, 6))
      .then(
        (urls) => alive && setPages(urls),
        (e: unknown) => alive && setError(e),
      )
    return () => {
      alive = false
    }
  }, [open, profile, content, resume.templateId])
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[92vh] overflow-y-auto sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>{resume.label || t.cvs.untitled}</DialogTitle>
        </DialogHeader>
        {pages === null && !error && (
          <p role="status" className="flex flex-col items-center gap-4 py-8 text-sm text-muted-foreground">
            <Mascot mood="thinking" />
            {t.cvs.drawing}
          </p>
        )}
        <InlineError error={error} />
        <div className="grid gap-3">
          {pages?.map((src, i) => (
            <img key={i} src={src} alt={t.cvs.pageOf(i + 1)} className="w-full rounded-md border bg-white" />
          ))}
        </div>
        {resume.hasFile && (
          <DialogFooter>
            <Button
              render={<a href={pageHref(`/cvs/${resume.id}/file`)} target="_blank" rel="noreferrer" />}
              nativeButton={false}
            >
              <DownloadIcon />
              {t.cvs.download}
            </Button>
          </DialogFooter>
        )}
      </DialogContent>
    </Dialog>
  )
}

function RenameDialog({
  resume,
  open,
  onOpenChange,
}: {
  resume: Resume
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const t = useT()
  const update = useUpdateResume()
  const [label, setLabel] = useState(resume.label)
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        onOpenChange(next)
        if (next) {
          setLabel(resume.label)
          update.reset()
        }
      }}
    >
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            update.mutate(
              { id: resume.id, label: label.trim() },
              {
                onSuccess: () => {
                  flash(t.cvs.renamed)
                  onOpenChange(false)
                },
              },
            )
          }}
        >
          <DialogHeader>
            <DialogTitle>{t.cvs.renameTitle}</DialogTitle>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor={`cv-name-${resume.id}`}>{t.cvs.nameLabel}</Label>
            <Input
              id={`cv-name-${resume.id}`}
              autoFocus
              maxLength={120}
              value={label}
              onFocus={(e) => e.currentTarget.select()}
              onChange={(e) => setLabel(e.target.value)}
            />
          </div>
          <InlineError error={update.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              {t.common.cancel}
            </Button>
            <Button type="submit" disabled={update.isPending || !label.trim() || label.trim() === resume.label}>
              {update.isPending && <Spinner />}
              {t.cvs.save}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
