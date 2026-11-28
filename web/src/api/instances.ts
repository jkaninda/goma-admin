import api from './client'

/** A route as embedded in an instance response. */
export interface InstanceRoute {
  id: number
  instanceId: number
  name: string
  config: Record<string, any>
  createdAt?: string
  updatedAt?: string
}

/** A middleware as embedded in an instance response. */
export interface InstanceMiddleware {
  id: number
  instanceId?: number
  name: string
  type: string
  config?: Record<string, any>
}

export type ReloadStatus = 'ok' | 'error' | ''

export interface Instance {
  id: number
  name: string
  environment: string
  description: string
  endpoint: string
  enableMetrics: boolean
  metricsEndpoint: string
  metricsAuthType: string
  hasMetricsAuth: boolean
  healthEndpoint: string
  version: string
  region: string
  tags: string[]
  lastSeen: string | null
  status: string
  enabled: boolean
  builtIn: boolean
  repositoryId: number | null
  repositoryPath: string
  autoSync: boolean
  writeConfig: boolean
  includeDockerRoutes: boolean

  // Reload: Admin calls the gateway's reload endpoint (gateway.reload).
  reloadEnabled: boolean
  reloadUrl?: string
  hasReloadToken: boolean
  lastReloadAt?: string | null
  lastReloadStatus?: ReloadStatus
  lastReloadMessage?: string
  lastReloadRoutes?: number

  // Route health: the gateway's /healthz/routes (monitoring.enableRouteHealthCheck).
  routeHealthEnabled: boolean
  routeHealthEndpoint?: string

  // Analytics: the Redis stream the gateway writes (gateway.analytics).
  analyticsEnabled: boolean
  hasAnalyticsRedis: boolean
  analyticsStream?: string
  analyticsGatewayId?: string

  gatewayConfig?: Record<string, unknown>
  metadata: Record<string, unknown>
  createdAt: string
  updatedAt: string
  routes?: InstanceRoute[]
  middlewares?: InstanceMiddleware[]
}

export interface InstanceCreateRequest {
  name: string
  environment: string
  description?: string
  endpoint: string
  enableMetrics?: boolean
  metricsEndpoint?: string
  metricsAuthType?: string
  metricsAuthValue?: string
  healthEndpoint?: string
  version?: string
  region?: string
  tags?: string[]
  repositoryId?: number | null
  repositoryPath?: string
  autoSync?: boolean
  writeConfig?: boolean
  includeDockerRoutes?: boolean

  reloadEnabled?: boolean
  reloadUrl?: string
  /** Blank keeps the stored token. */
  reloadToken?: string
  clearReloadToken?: boolean

  routeHealthEnabled?: boolean
  routeHealthEndpoint?: string

  analyticsEnabled?: boolean
  /** Blank keeps the stored URL. */
  analyticsRedisUrl?: string
  clearAnalyticsRedis?: boolean
  analyticsStream?: string
  analyticsGatewayId?: string
}

export interface ImportResult {
  created: number
  updated: number
  errors?: string[]
}

export interface ReloadResult {
  status: string
  routes: number
  durationMs: number
  error?: string
}

export type RouteHealthStatus = 'healthy' | 'degraded' | 'unhealthy'

export interface RouteHealthEntry {
  name: string
  status: string
  error?: string
}

export interface RouteHealth {
  status: RouteHealthStatus
  gatewayStatus?: string
  healthy: number
  unhealthy: number
  routes: RouteHealthEntry[] | null
  checkedAt: string
}

export type IssueSeverity = 'error' | 'warning'

export interface ConfigIssue {
  severity: IssueSeverity
  path?: string
  message: string
}

export interface ResourceCompatibility {
  id: number
  name: string
  type?: string
  issues: ConfigIssue[]
}

export interface CompatibilityReport {
  instanceId: number
  gatewayVersion: string
  /** Counts resources, not individual issues. */
  summary: { checked: number; withErrors: number; withWarnings: number }
  routes: ResourceCompatibility[] | null
  middlewares: ResourceCompatibility[] | null
}

export const instancesApi = {
  list() {
    return api.get<Instance[]>('/instances')
  },
  get(id: number) {
    return api.get<Instance>(`/instances/${id}`)
  },
  create(data: InstanceCreateRequest) {
    return api.post<Instance>('/instances', data)
  },
  update(id: number, data: Partial<InstanceCreateRequest>) {
    return api.put<Instance>(`/instances/${id}`, data)
  },
  patch(id: number, data: { writeConfig?: boolean; includeDockerRoutes?: boolean }) {
    return api.patch<Instance>(`/instances/${id}`, data)
  },
  delete(id: number) {
    return api.delete(`/instances/${id}`)
  },
  getStats() {
    return api.get('/instances/stats')
  },
  getHealthy() {
    return api.get<Instance[]>('/instances/healthy')
  },
  exportConfig(id: number) {
    return api.get(`/instances/${id}/export`, {
      responseType: 'text',
      headers: { Accept: 'application/x-yaml' },
    })
  },
  importConfig(id: number, yamlContent: string) {
    return api.post<ImportResult>(`/instances/${id}/import`, yamlContent, {
      headers: { 'Content-Type': 'application/x-yaml' },
    })
  },
  copyTo(sourceId: number, targetId: number) {
    return api.post<ImportResult>(`/instances/${sourceId}/copy-to/${targetId}`)
  },
  checkHealth(id: number) {
    return api.post<{ status: string }>(`/instances/${id}/check-health`)
  },
  syncRepo(id: number) {
    return api.post<ImportResult>(`/instances/${id}/sync-repo`)
  },
  /** Ask the gateway to reload its providers now. 502 when the gateway refuses or is unreachable. */
  reload(id: number) {
    return api.post<ReloadResult>(`/instances/${id}/reload`)
  },
  /** Live per-route health from the gateway. Needs routeHealthEnabled. */
  routeHealth(id: number) {
    return api.get<RouteHealth>(`/instances/${id}/route-health`)
  },
  /** The instance's routes and middlewares checked against Goma Gateway 1.x. */
  compatibility(id: number) {
    return api.get<CompatibilityReport>(`/instances/${id}/compatibility`)
  },
}
