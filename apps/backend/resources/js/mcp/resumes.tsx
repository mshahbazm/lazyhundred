import { ChevronRight, FileText } from 'lucide-react'
import type { Resume } from '../../../../../packages/shared/src/contracts/resumes'
import { Empty, External, Progress, useApp, type Preview } from './ui'

export function Library({ items }: { items: Resume[] }) {
  const { t, open } = useApp()
  return items.length ? (
    <div className="divide-y">
      {items.map((cv) => (
        <button
          key={cv.id}
          className="flex w-full items-center gap-3 px-4 py-3 text-left hover:bg-muted"
          onClick={() => open('preview_cv', { resumeId: cv.id })}
        >
          <FileText className="shrink-0 text-brand-strong" size={20} />
          <span className="min-w-0 flex-1">
            <span className="sr-only">{t.preview} · </span>
            <span className="block font-semibold">{cv.label}</span>
            <span className="block text-xs text-muted-foreground">
              {[
                cv.isDefault ? t.default : null,
                cv.templateId || cv.fileName,
                cv.status === 'writing' ? t.loading : cv.status === 'failed' ? t.failed : null,
              ]
                .filter(Boolean)
                .join(' · ')}
            </span>
          </span>
          <ChevronRight className="shrink-0 text-muted-foreground" size={16} />
        </button>
      ))}
    </div>
  ) : (
    <Empty />
  )
}
function Bullets({ items }: { items: string[] }) {
  return (
    <ul className="list-disc space-y-1 pl-4">
      {items?.map((line, i) => (
        <li key={i}>{line}</li>
      ))}
    </ul>
  )
}
export function CV({ cv }: { cv: Preview }) {
  const { t } = useApp()
  const c = cv.content
  if (cv.status === 'writing') return <Progress tool="preview_cv" id={cv.id} />
  return (
    <div className="bg-muted p-3">
      <div className="mb-2 flex flex-wrap justify-between gap-2 text-xs text-muted-foreground">
        <span>{cv.label}</span>
        <span className="flex flex-wrap gap-2">
          {t.text}
          {cv.dashboardUrl && <External url={cv.dashboardUrl} label={cv.content || cv.text ? 'PDF' : t.cvs} />}
        </span>
      </div>
      <article className="mx-auto max-w-xl space-y-3 rounded-md border bg-background p-5 text-[13px] leading-relaxed shadow-sm min-[480px]:p-8">
        {c ? (
          <>
            <h2 className="border-b-2 border-brand pb-2 text-2xl font-semibold">{c.headline || cv.label}</h2>
            <p className="whitespace-pre-line">{c.summary}</p>
            <Bullets items={c.highlights} />
            {!!c.skills?.length && (
              <section>
                <h3 className="font-bold text-brand-strong">{t.skills}</h3>
                {c.skills.join(' · ')}
              </section>
            )}
            {!!c.work?.length && <h3 className="border-b font-bold text-brand-strong">{t.work}</h3>}
            {c.work?.map((w, i) => (
              <section key={i}>
                <div className="mb-1 flex flex-wrap justify-between gap-1">
                  <strong>{[w.title, w.company].filter(Boolean).join(' · ')}</strong>
                  <span className="text-muted-foreground">
                    {[w.startYear, w.current ? t.current : w.endYear].filter(Boolean).join(' – ')}
                  </span>
                </div>
                <Bullets items={w.bullets} />
              </section>
            ))}
            {!!c.education?.length && <h3 className="border-b font-bold text-brand-strong">{t.education}</h3>}
            {c.education?.map((e, i) => (
              <section key={i}>
                <strong>{[e.degree, e.fieldOfStudy, e.school, e.endYear].filter(Boolean).join(' · ')}</strong>
                <p>{e.description}</p>
              </section>
            ))}
          </>
        ) : (
          <p className="whitespace-pre-wrap">
            {cv.text || (cv.status === 'failed' ? t.failed : t.unavailable)}
            {cv.truncated ? '…' : ''}
          </p>
        )}
      </article>
    </div>
  )
}
