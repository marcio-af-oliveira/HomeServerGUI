// Converts "#rrggbb" to the "H S% L%" triple the Tailwind colour tokens use
// (see `hsl(var(--primary) / <alpha-value>)` in tailwind.config.js).
export function hexToHslTriple(hex: string): string | null {
  const m = /^#([0-9a-f]{6})$/i.exec(hex)
  if (!m) return null

  const n = parseInt(m[1], 16)
  const r = ((n >> 16) & 255) / 255
  const g = ((n >> 8) & 255) / 255
  const b = (n & 255) / 255

  const max = Math.max(r, g, b)
  const min = Math.min(r, g, b)
  const l = (max + min) / 2
  const d = max - min

  let h = 0
  let s = 0
  if (d !== 0) {
    s = d / (1 - Math.abs(2 * l - 1))
    if (max === r) h = ((g - b) / d) % 6
    else if (max === g) h = (b - r) / d + 2
    else h = (r - g) / d + 4
    h *= 60
    if (h < 0) h += 360
  }

  return `${Math.round(h)} ${Math.round(s * 100)}% ${Math.round(l * 100)}%`
}

// Re-colours everything that uses the primary colour (active menu entry, icon
// tint, buttons, focus rings). An inline style on <html> beats the light and
// dark theme defaults in style.css.
export function applyAccent(hex: string) {
  const triple = hexToHslTriple(hex)
  if (!triple) return
  const style = document.documentElement.style
  style.setProperty('--primary', triple)
  style.setProperty('--ring', triple)
}
