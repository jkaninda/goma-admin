interface ApiErrorLike {
  response?: { status?: number; data?: { message?: string } | string }
  message?: string
}

export function errorStatus(err: unknown): number | undefined {
  return (err as ApiErrorLike)?.response?.status
}

export function isForbidden(err: unknown): boolean {
  return errorStatus(err) === 403
}

/**
 * A readable message for a failed API call. A 403 says which role the action
 * needs instead of the backend's generic "Insufficient permissions".
 */
export function apiErrorMessage(err: unknown, fallback = 'Request failed', role: 'admin' | 'user' = 'admin'): string {
  const e = err as ApiErrorLike
  if (isForbidden(err)) {
    return role === 'admin'
      ? 'Permission denied: this action needs the admin role.'
      : 'Permission denied: your role cannot make changes.'
  }
  const data = e?.response?.data
  if (typeof data === 'string' && data.trim()) return data
  if (data && typeof data === 'object' && data.message) return data.message
  return fallback
}
