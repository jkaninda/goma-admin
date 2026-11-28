import type { ValidationIssue } from '@/api/routes'

/** The message of an API error (okapi's `{code, message, details}`), or `fallback`. */
export function apiErrorMessage(e: unknown, fallback: string): string {
  const data = (e as any)?.response?.data
  if (typeof data === 'string' && data.trim()) return data
  return data?.message || data?.details || data?.error || fallback
}

export function apiErrorStatus(e: unknown): number | undefined {
  return (e as any)?.response?.status
}

/**
 * Turns a create/update 400 message ("config.<path>: <message>; ...") back
 * into issues so they can be shown next to their fields.
 */
export function parseServerIssues(message: string): ValidationIssue[] {
  return message
    .split('; ')
    .map(s => s.trim())
    .filter(Boolean)
    .map(part => {
      const m = /^config\.([^:\s]+): (.*)$/s.exec(part)
      if (m) return { severity: 'error' as const, path: m[1], message: m[2] }
      return { severity: 'error' as const, message: part }
    })
}
