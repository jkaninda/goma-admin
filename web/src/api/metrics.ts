import api from './client'

export interface CountMetric {
  key: string
  value: number
}

export interface RouteMetric {
  routeName: string
  totalRequests: number
  errorCount: number
  errorRate: number
  avgLatencyMs: number
  p95LatencyMs?: number
  avgUpstreamMs?: number
  requestBytes?: number
  responseBytes?: number
  errorsIntercepted?: number
  compressionSavedPct?: number
}

export interface CompressionMetrics {
  bytesIn: number
  bytesOut: number
  savedPct: number
  byEncoding: CountMetric[] | null
  skippedByReason: CountMetric[] | null
}

export interface InstanceMetrics {
  totalRequests: number
  totalErrors: number
  errorRate: number
  avgLatencyMs: number
  p95LatencyMs?: number
  avgUpstreamMs?: number
  requestBytes?: number
  responseBytes?: number
  realtimeVisitors: number
  routesCount: number
  middlewaresCount: number
  uptimeSeconds: number
  /** Requests by status class: 2xx, 3xx, 4xx, 5xx. */
  statusClasses?: Record<string, number> | null
  countries?: CountMetric[] | null
  geoBlockDenied?: CountMetric[] | null
  backendEjections?: CountMetric[] | null
  compression?: CompressionMetrics | null
  routeMetrics: RouteMetric[] | null
}

export type HistoryRange = '1h' | '6h' | '24h' | '168h'

export interface HistoryPoint {
  at: string
  requests: number
  errors: number
  requestsPerSec: number
  errorRate: number
  avgLatencyMs: number
  responseBytes: number
  realtimeVisitors: number
  /** The gateway restarted (counters reset) before this point. */
  restart?: boolean
}

export interface MetricsHistory {
  instanceId: number
  range: string
  step: string
  points: HistoryPoint[] | null
}

export const metricsApi = {
  getMetrics(instanceId: number) {
    return api.get<InstanceMetrics>(`/instances/${instanceId}/metrics`)
  },
  getHistory(instanceId: number, range: HistoryRange = '24h') {
    return api.get<MetricsHistory>(`/instances/${instanceId}/metrics/history`, { params: { range } })
  },
  getRawMetrics(instanceId: number) {
    return api.get<string>(`/instances/${instanceId}/metrics/raw`, {
      responseType: 'text',
    })
  },
}
