export function formatNumber(n: number | null | undefined): string {
  if (n == null || !isFinite(n)) return '0'
  const abs = Math.abs(n)
  if (abs >= 1_000_000) return (n / 1_000_000).toFixed(1) + 'M'
  if (abs >= 1_000) return (n / 1_000).toFixed(1) + 'K'
  if (Number.isInteger(n)) return String(n)
  return n.toFixed(abs < 10 ? 2 : 1)
}

export function formatBytes(n: number | null | undefined): string {
  if (!n || !isFinite(n)) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  let v = n
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v.toFixed(v >= 100 || i === 0 ? 0 : 1)} ${units[i]}`
}

export function formatMs(n: number | null | undefined): string {
  if (n == null || !isFinite(n)) return '-'
  if (n >= 1000) return (n / 1000).toFixed(2) + 's'
  return (n >= 100 ? Math.round(n) : Number(n.toFixed(2))) + 'ms'
}

export function formatPct(n: number | null | undefined, digits = 1): string {
  if (n == null || !isFinite(n)) return '0%'
  return Number(n.toFixed(digits)) + '%'
}

export function formatUptime(seconds: number): string {
  if (seconds < 60) return Math.floor(seconds) + 's'
  if (seconds < 3600) return Math.floor(seconds / 60) + 'm'
  if (seconds < 86400) return Math.floor(seconds / 3600) + 'h'
  return Math.floor(seconds / 86400) + 'd'
}

export function relativeTime(dateStr: string | null | undefined): string {
  if (!dateStr) return 'never'
  const diffSec = Math.floor((Date.now() - new Date(dateStr).getTime()) / 1000)
  if (diffSec < 5) return 'just now'
  if (diffSec < 60) return `${diffSec}s ago`
  const diffMin = Math.floor(diffSec / 60)
  if (diffMin < 60) return `${diffMin}m ago`
  const diffHr = Math.floor(diffMin / 60)
  if (diffHr < 24) return `${diffHr}h ago`
  return `${Math.floor(diffHr / 24)}d ago`
}

/** Country code to a flag emoji; returns '' for anything that is not two letters. */
export function countryFlag(code: string): string {
  if (!/^[A-Za-z]{2}$/.test(code)) return ''
  const base = 0x1f1e6
  const upper = code.toUpperCase()
  return String.fromCodePoint(base + upper.charCodeAt(0) - 65, base + upper.charCodeAt(1) - 65)
}

export function downloadText(content: string, filename: string, type = 'application/x-yaml') {
  const blob = new Blob([content], { type })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  URL.revokeObjectURL(url)
}

export async function copyToClipboard(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    return false
  }
}
