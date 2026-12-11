const UNITS = ['B', 'KB', 'MB', 'GB', 'TB']

/** Format a byte count adaptively, e.g. 1536 -> "1.5 KB". */
export function formatBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 B'
  const i = Math.min(UNITS.length - 1, Math.floor(Math.log(value) / Math.log(1024)))
  const n = value / Math.pow(1024, i)
  return `${i === 0 ? Math.round(n) : n.toFixed(1)} ${UNITS[i]}`
}

/** Format a throughput in bytes per second as B/s, KB/s, MB/s... */
export function formatRate(bytesPerSecond: number): string {
  return `${formatBytes(bytesPerSecond)}/s`
}
