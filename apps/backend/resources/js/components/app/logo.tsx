// The LazyHundred mark: "100" on a blue tile, drawn as a face (apps/web/src/components/Mark.astro).
// The zeros are sleepy eyes; the 1 runs down into the smile. The full logo is "Lazy" then the mark.
import type { ReactNode } from 'react'
import { cn } from '@/lib/cn'
import concerned from '../../../../../../packages/shared/mascot/concerned.webp'
import excited from '../../../../../../packages/shared/mascot/excited.webp'
import love from '../../../../../../packages/shared/mascot/love.webp'
import sleepy from '../../../../../../packages/shared/mascot/sleepy.webp'
import still from '../../../../../../packages/shared/mascot/still.webp'
import thinking from '../../../../../../packages/shared/mascot/thinking.webp'
import wink from '../../../../../../packages/shared/mascot/wink.webp'
import winkLoop from '../../../../../../packages/shared/mascot/wink-loop.webp'
import winkRail from '../../../../../../packages/shared/mascot/wink-rail.webp'

export function LogoMark({ className }: { className?: string }) {
  return (
    <svg className={cn('size-7 shrink-0', className)} viewBox="0 0 128 128" aria-hidden="true">
      <rect width="128" height="128" rx="30" fill="var(--brand)" />
      <g transform="translate(3 -1)" stroke="#fff" strokeWidth="9" fill="none">
        <path d="M19 42l9-8v36C28 86 42 96 64 96C84 96 98 90 104 82" strokeLinecap="round" strokeLinejoin="round" />
        {[61, 92].map((cx) => (
          <g key={cx}>
            <ellipse cx={cx} cy="55" rx="10.5" ry="16.5" />
            <path d={`M${cx - 10.5} 55a10.5 16.5 0 0 1 21 0z`} fill="#fff" stroke="none" />
          </g>
        ))}
      </g>
    </svg>
  )
}

export function Logo({ className }: { className?: string }) {
  return (
    <span className={cn('flex items-center gap-1.5 text-[1.3rem] tracking-[-0.02em]', className)}>
      <span className="font-bold">Lazy</span>
      <LogoMark />
    </span>
  )
}

const expressions = { wink, winkLoop, winkRail, thinking, concerned, excited, love, sleepy }
export type Mood = keyof typeof expressions

/** winkLoop holds the final frame between blinks for a three-minute cycle. Each tile fills 4/7 of the frame. */
export function Mascot({ mood, className }: { mood: Mood; className?: string }) {
  return (
    <picture className={cn('pointer-events-none relative block size-11 shrink-0', className)}>
      <source media="(prefers-reduced-motion: reduce)" srcSet={still} />
      <img src={expressions[mood]} alt="" className="absolute top-1/2 left-1/2 w-[175%] max-w-none -translate-1/2" />
    </picture>
  )
}

/** A single message from the LazyHundred mascot in the expanded sidebar. */
export function MascotCard({ children, mood = 'wink' }: { children: ReactNode; mood?: Mood }) {
  return (
    <div className="relative mt-5 rounded-2xl border border-brand/15 bg-linear-to-b from-brand-soft to-background to-65% px-3 pb-3 text-center">
      <Mascot mood={mood} className="mx-auto -mt-5 mb-3" />
      {children}
    </div>
  )
}
