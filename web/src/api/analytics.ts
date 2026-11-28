import api from './client'
import type { CountMetric } from './metrics'

export type AnalyticsRange = '15m' | '1h' | '6h' | '24h'

export interface AnalyticsBucket {
  at: string
  requests: number
  errors: number
  visitors: number
}

/** One backend's share of a route's traffic: the canary vs stable split. Percentages are 0-100. */
export interface AnalyticsBackend {
  route: string
  backend: string
  requests: number
  share: number
  errorRate: number
  avgLatencyMs: number
}

export interface AnalyticsReport {
  instanceId: number
  stream: string
  from: string
  to: string
  route?: string
  events: number
  /** The read hit its event cap, so older events in the range were skipped. */
  truncated: boolean
  /** Oldest event read. Later than `from` means the stream does not reach back the whole range. */
  oldest?: string
  requests: number
  errors4xx: number
  errors5xx: number
  errorRate: number
  visitors: number
  avgLatencyMs: number
  p50LatencyMs: number
  p95LatencyMs: number
  p99LatencyMs: number
  avgUpstreamMs: number
  requestBytes: number
  responseBytes: number
  statusCodes: CountMetric[] | null
  methods: CountMetric[] | null
  topRoutes: CountMetric[] | null
  topPaths: CountMetric[] | null
  topCountries: CountMetric[] | null
  topHosts: CountMetric[] | null
  topReferrers: CountMetric[] | null
  topErrorPaths: CountMetric[] | null
  backends: AnalyticsBackend[] | null
  /** 60 equal buckets from `from` to `to`. */
  timeline: AnalyticsBucket[] | null
}

export const analyticsApi = {
  /** Needs analyticsEnabled on the instance. */
  get(instanceId: number, range: AnalyticsRange = '1h', route = '') {
    const params: Record<string, string> = { range }
    if (route) params.route = route
    return api.get<AnalyticsReport>(`/instances/${instanceId}/analytics`, { params })
  },
}
