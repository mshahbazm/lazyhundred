// Keep the default bottom-right anchor until the person moves the panel.
// Keep the preferred position when content temporarily grows or shrinks.
export function positionPanel(panel: HTMLElement, handle: HTMLElement) {
  let preferred: { x: number; y: number } | undefined
  let drag: { id: number; dx: number; dy: number } | undefined

  function place() {
    const rect = panel.getBoundingClientRect()
    if (!rect.width || !rect.height) return
    const width = document.documentElement.clientWidth
    const height = document.documentElement.clientHeight
    const x = preferred?.x ?? width - rect.width - 18
    const y = preferred?.y ?? height - rect.height - 18
    const left = Math.max(8, Math.min(x, width - rect.width - 8))
    const top = Math.max(8, Math.min(y, height - rect.height - 8))
    // A transformed application dialog (Teamtailor) can be the containing
    // block for a fixed panel. Translate viewport coordinates into its space.
    panel.style.left = left + panel.offsetLeft - rect.left + 'px'
    panel.style.top = top + panel.offsetTop - rect.top + 'px'
    panel.style.right = panel.style.bottom = 'auto'
  }

  handle.addEventListener('pointerdown', e => {
    if (!e.isPrimary || e.button !== 0 || drag) return
    const rect = panel.getBoundingClientRect()
    drag = { id: e.pointerId, dx: e.clientX - rect.left, dy: e.clientY - rect.top }
    handle.setPointerCapture(e.pointerId)
  })
  handle.addEventListener('pointermove', e => {
    if (drag?.id !== e.pointerId) return
    preferred = { x: e.clientX - drag.dx, y: e.clientY - drag.dy }
    place()
  })
  handle.addEventListener('lostpointercapture', () => { drag = undefined })
  handle.addEventListener('keydown', e => {
    const dx = Number(e.key === 'ArrowRight') - Number(e.key === 'ArrowLeft')
    const dy = Number(e.key === 'ArrowDown') - Number(e.key === 'ArrowUp')
    if (!dx && !dy) return
    e.preventDefault()
    e.stopPropagation()
    const rect = panel.getBoundingClientRect()
    const step = e.shiftKey ? 80 : 16
    preferred = { x: rect.left + step * dx, y: rect.top + step * dy }
    place()
  })
  new ResizeObserver(place).observe(panel)
  window.addEventListener('resize', place)
  return place
}
