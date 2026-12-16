import { MousePointerClickIcon, SearchCheckIcon } from 'lucide-react'
import { useT } from '@/i18n'

/** The two parts of a job search the profile helps with, available before upgrading. */
export function ProfileBenefits() {
  const { profile: p, about } = useT()
  return (
    <ul className="space-y-6">
      {[
        { Icon: SearchCheckIcon, title: about.match, body: p.introBody },
        { Icon: MousePointerClickIcon, title: p.introApply, body: p.introApplyBody },
      ].map(({ Icon, title, body }) => (
        <li key={title} className="flex gap-3.5">
          <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-brand-wash text-brand">
            <Icon className="size-5" strokeWidth={1.8} aria-hidden="true" />
          </span>
          <div>
            <h2 className="font-semibold tracking-tight">{title}</h2>
            <p className="mt-1 text-[0.9375rem] leading-relaxed text-pretty text-muted-foreground">{body}</p>
          </div>
        </li>
      ))}
    </ul>
  )
}
