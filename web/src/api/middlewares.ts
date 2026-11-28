import api from './client'
import type { Route, ValidationResult } from './routes'

export type { ValidationIssue, ValidationResult } from './routes'

/* ── Goma Gateway 1.x middleware envelope ──
 * A stored middleware is `{name, type, config}` where `config` is
 * `{paths?, rule?}`. The rule's shape depends on the type (see
 * components/forms/middlewareSpecs.ts). It may also be a string: an
 * encrypted (PGP-armored) rule only the gateway can read. */

export type MiddlewareRule = Record<string, unknown> | string

export interface MiddlewareConfig {
  /** Path patterns the middleware applies to; empty means the whole route. */
  paths?: string[]
  rule?: MiddlewareRule
  /** Unknown keys are preserved as-is. */
  [key: string]: unknown
}

export interface Middleware {
  id: number
  instanceId: number
  name: string
  type: string
  config: MiddlewareConfig
  createdAt: string
  updatedAt: string
}

export interface MiddlewareCreateRequest {
  name: string
  type: string
  config: MiddlewareConfig
}

export type MiddlewareCategory =
  | 'auth'
  | 'security'
  | 'traffic'
  | 'transform'
  | 'performance'
  | 'observability'

export interface MiddlewareTypeInfo {
  type: string
  name: string
  description: string
  category: MiddlewareCategory | string
  /** Set on alias entries (basic, jwt, ldap): the canonical type. */
  aliasOf?: string
}

export interface MiddlewareValidateRequest {
  name: string
  type: string
  config: MiddlewareConfig
}

export interface ImportResult {
  created: number
  updated: number
  errors?: string[]
}

export const middlewaresApi = {
  list(page = 0, size = 20, search = '') {
    const params: Record<string, unknown> = { page, size }
    if (search) params.q = search
    return api.get('/middlewares', { params })
  },
  get(id: number) {
    return api.get<Middleware>(`/middlewares/${id}`)
  },
  create(data: MiddlewareCreateRequest) {
    return api.post<Middleware>('/middlewares', data)
  },
  update(id: number, data: MiddlewareCreateRequest) {
    return api.put<Middleware>(`/middlewares/${id}`, data)
  },
  /** Returns 409 with the names of the routes using the middleware when it is still referenced. */
  delete(id: number) {
    return api.delete(`/middlewares/${id}`)
  },
  types() {
    return api.get<MiddlewareTypeInfo[]>('/middlewares/types')
  },
  /** Checks a middleware against the Goma 1.x schema without saving it. */
  validate(data: MiddlewareValidateRequest, signal?: AbortSignal) {
    return api.post<ValidationResult>('/middlewares/validate', data, { signal })
  },
  usage(id: number) {
    return api.get<Route[]>(`/middlewares/${id}/usage`)
  },
  search(query: string) {
    return api.get('/middlewares/search', { params: { q: query } })
  },
  importMiddlewares(yamlContent: string) {
    return api.post<ImportResult>('/import/middlewares', yamlContent, {
      headers: { 'Content-Type': 'application/x-yaml' },
    })
  },
}
