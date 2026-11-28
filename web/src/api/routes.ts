import api from './client'

/* ── Goma Gateway 1.x route schema ──
 * Mirrors internal/gomaconfig/schema.json (route.keys). A stored route is
 * `{name, config}` where `config` is the Goma route minus `name`. Every field is
 * optional here because stored configs may be partial or carry extra keys the
 * admin preserves verbatim. */

export type MatchSource = 'header' | 'cookie' | 'query' | 'ip'
export type MatchOperator =
  | 'equals'
  | 'not_equals'
  | 'contains'
  | 'not_contains'
  | 'starts_with'
  | 'ends_with'
  | 'regex'
  | 'in'

/** A canary condition. A backend matches a request only when all of its conditions hold. */
export interface BackendMatch {
  source?: MatchSource | string
  /** Header, query or cookie name; ignored for `ip`. */
  name?: string
  operator?: MatchOperator | string
  /** For `in`, a comma-separated list. */
  value?: string
}

export interface RouteBackend {
  endpoint?: string
  /** Relative weight in the pool; probability is weight / sum(weights). */
  weight?: number
  /** A matching exclusive canary receives 100% of the matching traffic. */
  exclusive?: boolean
  /** Resolves overlapping exclusive canaries; highest wins. */
  priority?: number
  match?: BackendMatch[]
}

export interface RouteHealthCheck {
  path?: string
  interval?: string
  timeout?: string
  healthyStatuses?: number[]
}

export interface RouteMaintenance {
  enabled?: boolean
  /** Defaults to 503. */
  statusCode?: number
  message?: string
  /** Full HTML page served instead of `message`. */
  html?: string
}

export interface RouteTLS {
  /** CertManager provider name; "" uses the default provider, "none" opts out. */
  provider?: string
  certificate?: {
    /** PEM content, file path, or encrypted value. */
    cert?: string
    key?: string
  }
}

export interface RouteSecurity {
  /** Defaults to true. */
  forwardHostHeaders?: boolean
  enableExploitProtection?: boolean
  /** Upstream TLS / mTLS. */
  tls?: {
    insecureSkipVerify?: boolean
    rootCAs?: string
    clientCert?: string
    clientKey?: string
  }
}

export interface RouteConfig {
  path?: string
  rewrite?: string
  priority?: number
  /** Defaults to true. */
  enabled?: boolean
  hosts?: string[]
  methods?: string[]
  /** A route needs `target` or `backends`. */
  target?: string
  backends?: RouteBackend[]
  healthCheck?: RouteHealthCheck
  maintenance?: RouteMaintenance
  tls?: RouteTLS
  security?: RouteSecurity
  disableMetrics?: boolean
  middlewares?: string[]
  /** Unknown keys are preserved as-is. */
  [key: string]: unknown
}

export interface Route {
  id: number
  instanceId: number
  name: string
  config: RouteConfig
  createdAt: string
  updatedAt: string
}

export interface RouteCreateRequest {
  name: string
  config: RouteConfig
}

/* ── Validation (shared with middlewares) ── */

export interface ValidationIssue {
  severity: 'error' | 'warning'
  /** Location within the config, e.g. `backends[0].match[1].operator`. */
  path?: string
  message: string
}

export interface ValidationResult {
  valid: boolean
  gatewayVersion: string
  issues: ValidationIssue[]
}

export interface RouteValidateRequest {
  id?: number
  name: string
  config: RouteConfig
}

export interface ImportResult {
  created: number
  updated: number
  errors?: string[]
}

export const routesApi = {
  list(page = 0, size = 20, search = '') {
    const params: Record<string, unknown> = { page, size }
    if (search) params.q = search
    return api.get('/routes', { params })
  },
  get(id: number) {
    return api.get<Route>(`/routes/${id}`)
  },
  create(data: RouteCreateRequest) {
    return api.post<Route>('/routes', data)
  },
  update(id: number, data: RouteCreateRequest) {
    return api.put<Route>(`/routes/${id}`, data)
  },
  delete(id: number) {
    return api.delete(`/routes/${id}`)
  },
  /** Checks a route against the Goma 1.x schema without saving it. */
  validate(data: RouteValidateRequest, signal?: AbortSignal) {
    return api.post<ValidationResult>('/routes/validate', data, { signal })
  },
  findByPath(path: string) {
    return api.get('/routes/find', { params: { path } })
  },
  importRoutes(yamlContent: string) {
    return api.post<ImportResult>('/import/routes', yamlContent, {
      headers: { 'Content-Type': 'application/x-yaml' },
    })
  },
}
