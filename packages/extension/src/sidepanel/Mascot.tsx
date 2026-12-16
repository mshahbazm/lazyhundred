import wink from '../../../shared/mascot/wink.webp'
import still from '../../../shared/mascot/still.webp'

export function Mascot({ className }: { className?: string }) {
  return (
    <picture className={className}>
      <source media="(prefers-reduced-motion: reduce)" srcSet={still} />
      <img src={wink} alt="" />
    </picture>
  )
}
