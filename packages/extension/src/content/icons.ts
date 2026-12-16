// Build the two shadow-root icons with SVG nodes. No HTML parsing on job pages.
function svg<K extends keyof SVGElementTagNameMap>(tag: K, attrs: Record<string, string>) {
  const node = document.createElementNS('http://www.w3.org/2000/svg', tag)
  for (const [name, value] of Object.entries(attrs)) node.setAttribute(name, value)
  return node
}

export function brandMark(className: string) {
  const mark = svg('svg', { class: className, viewBox: '0 0 128 128', 'aria-hidden': 'true' })
  const face = svg('g', { transform: 'translate(3 -1)', fill: 'none', stroke: '#fff', 'stroke-width': '9' })
  face.append(
    svg('path', {
      d: 'M19 42l9-8v36C28 86 42 96 64 96C84 96 98 90 104 82',
      'stroke-linecap': 'round', 'stroke-linejoin': 'round',
    }),
    svg('ellipse', { cx: '61', cy: '55', rx: '10.5', ry: '16.5' }),
    svg('ellipse', { cx: '92', cy: '55', rx: '10.5', ry: '16.5' }),
    svg('path', { d: 'M50.5 55a10.5 16.5 0 0 1 21 0zM81.5 55a10.5 16.5 0 0 1 21 0z', fill: '#fff', stroke: 'none' }),
  )
  mark.append(svg('rect', { width: '128', height: '128', rx: '30', fill: '#0b63e5' }), face)
  return mark
}

export function menuCaret() {
  const icon = svg('svg', {
    width: '13', height: '13', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor',
    'stroke-width': '2.5', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true',
  })
  icon.append(svg('path', { d: 'm6 9 6 6 6-6' }))
  return icon
}

export function panelIcon(name: 'grip' | 'minimize' | 'restore' | 'close') {
  const icon = svg('svg', {
    width: '16', height: '16', viewBox: '0 0 16 16', fill: 'none', stroke: 'currentColor',
    'stroke-width': '1.5', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true',
  })
  const paths = {
    grip: 'M5.5 3h.1M10.5 3h.1M5.5 8h.1M10.5 8h.1M5.5 13h.1M10.5 13h.1',
    minimize: 'M3 8h10',
    restore: 'M3 8h10M8 3v10',
    close: 'M3.5 3.5l9 9m0-9-9 9',
  }
  if (name === 'grip') icon.setAttribute('stroke-width', '2.3')
  icon.append(svg('path', { d: paths[name] }))
  return icon
}
