<template>
  <div class="ap">
    <FeatureDisabled
      v-if="!instance.analyticsEnabled"
      title="Analytics are off"
      :can-enable="auth.isAdmin"
      @enable="$emit('edit')"
    >
      The gateway can write one event per request to a Redis stream. Set <code>gateway.analytics.enabled: true</code>
      and a <code>gateway.redis</code> connection on the gateway, then enable analytics in the instance settings with a
      Redis URL that Admin can reach.
    </FeatureDisabled>

    <template v-else>
      <div class="ap-filters">
        <div class="segmented" role="group" aria-label="Analytics range">
          <button v-for="r in ranges" :key="r" :class="{ active: range === r }" @click="range = r">{{ r }}</button>
        </div>
        <select v-model="route" class="form-select ap-route" aria-label="Route">
          <option value="">All routes</option>
          <option v-for="name in routeNames" :key="name" :value="name">{{ name }}</option>
        </select>
        <span v-if="report" class="ap-muted">stream <span class="text-mono">{{ report.stream }}</span><template v-if="instance.analyticsGatewayId"> · gateway <span class="text-mono">{{ instance.analyticsGatewayId }}</span></template></span>
        <button class="btn btn-secondary btn-sm ap-refresh" :disabled="loading" @click="load">{{ loading ? 'Loading...' : 'Refresh' }}</button>
      </div>

      <div v-if="loading && !report" class="card card-body ap-center"><div class="spinner"></div></div>
      <div v-else-if="error" class="notice notice-danger">{{ error }}</div>

      <template v-else-if="report">
        <div v-if="report.truncated" class="notice notice-warning">
          Only the most recent {{ formatNumber(report.events) }} events were read; older traffic in this range is not counted.
        </div>
        <div v-else-if="coverageGap" class="notice notice-info">
          The stream only reaches back to {{ new Date(report.oldest || '').toLocaleString() }}, so this covers less than {{ range }}:
          the gateway started writing events recently, or it trims the stream.
        </div>

        <div class="card">
          <div class="card-body">
            <div class="kpi-grid">
              <div class="kpi"><span class="kpi-value">{{ formatNumber(report.requests) }}</span><span class="kpi-label">Requests</span></div>
              <div class="kpi"><span class="kpi-value">{{ formatNumber(report.visitors) }}</span><span class="kpi-label">Visitors</span></div>
              <div class="kpi">
                <span class="kpi-value" :class="{ 'is-danger': report.errorRate > 5 }">{{ formatPct(report.errorRate) }}</span>
                <span class="kpi-label">Error rate</span>
                <span class="kpi-sub">{{ formatNumber(report.errors4xx) }} 4xx · {{ formatNumber(report.errors5xx) }} 5xx</span>
              </div>
              <div class="kpi"><span class="kpi-value">{{ formatMs(report.p50LatencyMs) }}</span><span class="kpi-label">p50 latency</span></div>
              <div class="kpi"><span class="kpi-value">{{ formatMs(report.p95LatencyMs) }}</span><span class="kpi-label">p95 latency</span></div>
              <div class="kpi"><span class="kpi-value">{{ formatMs(report.p99LatencyMs) }}</span><span class="kpi-label">p99 latency</span></div>
              <div class="kpi">
                <span class="kpi-value">{{ formatMs(report.avgUpstreamMs) }}</span>
                <span class="kpi-label">Avg upstream</span>
                <span class="kpi-sub">of {{ formatMs(report.avgLatencyMs) }} avg total</span>
              </div>
              <div class="kpi">
                <span class="kpi-value">{{ formatBytes(report.responseBytes) }}</span>
                <span class="kpi-label">Sent</span>
                <span class="kpi-sub">{{ formatBytes(report.requestBytes) }} received</span>
              </div>
            </div>

            <div class="ap-timeline">
              <div class="panel-subtitle">Requests over time</div>
              <LineChart
                :times="timeline.map(b => b.at)"
                :series="[
                  { name: 'Requests', values: timeline.map(b => b.requests), color: 'var(--primary-500)' },
                  { name: 'Errors', values: timeline.map(b => b.errors), color: 'var(--danger-500)' },
                ]"
                :height="160"
                :format="formatNumber"
                :show-date="range === '24h'"
                aria-label="Requests and errors over time"
              />
            </div>
          </div>
        </div>

        <!-- Canary / backend split -->
        <div class="card">
          <div class="card-header">
            <h2>Backends</h2>
            <span class="ap-muted">traffic split per route, e.g. canary vs stable</span>
          </div>
          <div class="card-body ap-table-body">
            <p v-if="!backendGroups.length" class="ap-muted ap-pad">
              No backend data. Routes with several <code class="inline-code">backends</code> (weighted or canary) show their split here.
            </p>
            <div v-else class="table-wrapper">
              <table class="panel-table">
                <thead>
                  <tr>
                    <th>Route</th>
                    <th>Backend</th>
                    <th class="text-right">Requests</th>
                    <th class="ap-share-col">Share</th>
                    <th class="text-right">Error rate</th>
                    <th class="text-right">Avg latency</th>
                  </tr>
                </thead>
                <tbody>
                  <template v-for="g in backendGroups" :key="g.route">
                    <tr v-for="(b, i) in g.items" :key="g.route + b.backend">
                      <td class="text-mono">{{ i === 0 ? g.route : '' }}</td>
                      <td class="text-mono ap-backend" :title="b.backend">{{ b.backend || '(single target)' }}</td>
                      <td class="text-right">{{ formatNumber(b.requests) }}</td>
                      <td>
                        <div class="ap-share">
                          <div class="ap-share-track"><div class="ap-share-fill" :style="{ width: b.share + '%' }"></div></div>
                          <span>{{ formatPct(b.share) }}</span>
                        </div>
                      </td>
                      <td class="text-right" :class="{ 'ap-danger': b.errorRate > 5 }">{{ formatPct(b.errorRate) }}</td>
                      <td class="text-right">{{ formatMs(b.avgLatencyMs) }}</td>
                    </tr>
                  </template>
                </tbody>
              </table>
            </div>
          </div>
        </div>

        <!-- Top lists -->
        <div class="ap-lists">
          <div v-for="list in lists" :key="list.title" class="card">
            <div class="card-header"><h2>{{ list.title }}</h2></div>
            <div class="card-body ap-list-body">
              <BarList
                :items="list.items"
                :format="formatNumber"
                :color="list.color"
                :label-prefix="list.flags ? countryFlag : undefined"
                :empty-text="list.empty"
              />
            </div>
          </div>
        </div>
      </template>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import type { Instance } from '@/api/instances'
import { analyticsApi, type AnalyticsBackend, type AnalyticsRange, type AnalyticsReport } from '@/api/analytics'
import type { CountMetric } from '@/api/metrics'
import { apiErrorMessage } from '@/api/errors'
import { useAuthStore } from '@/stores/auth'
import { countryFlag, formatBytes, formatMs, formatNumber, formatPct } from '@/utils/format'
import FeatureDisabled from './FeatureDisabled.vue'
import LineChart from '@/components/charts/LineChart.vue'
import BarList from '@/components/charts/BarList.vue'

const props = defineProps<{ instance: Instance }>()
defineEmits<{ edit: [] }>()

const auth = useAuthStore()
const ranges: AnalyticsRange[] = ['15m', '1h', '6h', '24h']
const range = ref<AnalyticsRange>('1h')
const route = ref('')
const report = ref<AnalyticsReport | null>(null)
const loading = ref(false)
const error = ref('')

const routeNames = computed(() => {
  const names = new Set<string>((props.instance.routes || []).map((r) => r.name))
  for (const r of report.value?.topRoutes || []) names.add(r.key)
  return [...names].sort()
})

const timeline = computed(() => report.value?.timeline || [])

const coverageGap = computed(() => {
  const r = report.value
  if (!r?.oldest || !r.requests) return false
  // Allow one bucket of slack before calling the range incomplete.
  const bucket = (new Date(r.to).getTime() - new Date(r.from).getTime()) / 60
  return new Date(r.oldest).getTime() - new Date(r.from).getTime() > bucket
})

const backendGroups = computed(() => {
  const groups = new Map<string, AnalyticsBackend[]>()
  for (const b of report.value?.backends || []) {
    if (!groups.has(b.route)) groups.set(b.route, [])
    groups.get(b.route)!.push(b)
  }
  return [...groups.entries()].map(([r, items]) => ({ route: r, items: items.sort((a, b) => b.requests - a.requests) }))
})

interface ListDef {
  title: string
  items: CountMetric[] | null
  color?: string
  flags?: boolean
  empty?: string
}

const lists = computed<ListDef[]>(() => {
  const r = report.value
  if (!r) return []
  return [
    { title: 'Top routes', items: r.topRoutes },
    { title: 'Top paths', items: r.topPaths },
    { title: 'Error paths', items: r.topErrorPaths, color: 'var(--danger-500)', empty: 'No errors' },
    { title: 'Status codes', items: r.statusCodes, color: 'var(--text-muted)' },
    { title: 'Countries', items: r.topCountries, flags: true, empty: 'No country data. The gateway needs a GeoIP database.' },
    { title: 'Hosts', items: r.topHosts },
    { title: 'Referrers', items: r.topReferrers, empty: 'No referrers' },
    { title: 'Methods', items: r.methods, color: 'var(--text-muted)' },
  ]
})

async function load() {
  if (!props.instance.analyticsEnabled) return
  loading.value = true
  error.value = ''
  try {
    report.value = (await analyticsApi.get(props.instance.id, range.value, route.value)).data
  } catch (err) {
    error.value = apiErrorMessage(err, 'Failed to read analytics from Redis')
  } finally {
    loading.value = false
  }
}

let timer: number | undefined
onMounted(() => {
  load()
  timer = window.setInterval(() => {
    if (document.visibilityState === 'visible') load()
  }, 30_000)
})
onUnmounted(() => window.clearInterval(timer))
watch([range, route], load)
watch(() => props.instance.analyticsEnabled, load)
</script>

<style scoped>
.ap {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.ap-filters {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.ap-route {
  width: auto;
  min-width: 160px;
  padding-top: 6px;
  padding-bottom: 6px;
  font-size: 13px;
}

.ap-refresh {
  margin-left: auto;
}

.ap-muted {
  font-size: 12px;
  color: var(--text-muted);
}

.ap-center {
  display: flex;
  justify-content: center;
}

.ap-timeline {
  margin-top: 24px;
}

.ap-table-body {
  padding: 0;
}

.ap-pad {
  padding: 16px 24px;
}

.ap-backend {
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ap-share-col {
  min-width: 160px;
}

.ap-share {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--text-secondary);
}

.ap-share-track {
  flex: 1;
  height: 6px;
  background: var(--bg-tertiary);
  border-radius: 3px;
  overflow: hidden;
}

.ap-share-fill {
  height: 100%;
  background: var(--primary-500);
  border-radius: 3px;
}

.ap-danger {
  color: var(--danger-600) !important;
}

.ap-lists {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 16px;
}

.ap-list-body {
  padding: 12px 16px;
}

.text-right {
  text-align: right;
}
</style>
