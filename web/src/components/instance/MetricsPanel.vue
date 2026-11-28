<template>
  <div class="mp">
    <FeatureDisabled
      v-if="!instance.enableMetrics"
      title="Metrics are off"
      :can-enable="auth.isAdmin"
      @enable="$emit('edit')"
    >
      Set <code>gateway.monitoring.enableMetrics: true</code> on the gateway so it serves Prometheus metrics,
      then enable metrics in the instance settings. Admin samples them every minute for the history charts.
    </FeatureDisabled>

    <template v-else>
      <!-- Current counters -->
      <div class="card">
        <div class="card-header">
          <h2>Metrics</h2>
          <div class="mp-head-right">
            <span v-if="metrics" class="mp-muted">since gateway start ({{ formatUptime(metrics.uptimeSeconds) }} ago)</span>
            <button class="btn btn-secondary btn-sm" :disabled="loading" @click="loadMetrics">
              {{ loading ? 'Loading...' : 'Refresh' }}
            </button>
          </div>
        </div>
        <div class="card-body">
          <div v-if="loading && !metrics" class="mp-center"><div class="spinner"></div></div>
          <div v-else-if="error" class="notice notice-danger">{{ error }}</div>
          <template v-else-if="metrics">
            <div class="kpi-grid">
              <div class="kpi">
                <span class="kpi-value">{{ formatNumber(metrics.totalRequests) }}</span>
                <span class="kpi-label">Requests</span>
              </div>
              <div class="kpi">
                <span class="kpi-value" :class="{ 'is-danger': metrics.errorRate > 5 }">{{ formatPct(metrics.errorRate) }}</span>
                <span class="kpi-label">Error rate</span>
                <span class="kpi-sub">{{ formatNumber(metrics.totalErrors) }} errors</span>
              </div>
              <div class="kpi">
                <span class="kpi-value">{{ formatMs(metrics.avgLatencyMs) }}</span>
                <span class="kpi-label">Avg latency</span>
              </div>
              <div class="kpi">
                <span class="kpi-value">{{ formatMs(metrics.p95LatencyMs) }}</span>
                <span class="kpi-label">p95 latency</span>
              </div>
              <div class="kpi">
                <span class="kpi-value">{{ formatMs(metrics.avgUpstreamMs) }}</span>
                <span class="kpi-label">Avg upstream</span>
                <span class="kpi-sub">time spent in backends</span>
              </div>
              <div class="kpi">
                <span class="kpi-value">{{ formatNumber(metrics.realtimeVisitors) }}</span>
                <span class="kpi-label">Active visitors</span>
              </div>
              <div class="kpi">
                <span class="kpi-value">{{ formatBytes(metrics.requestBytes) }}</span>
                <span class="kpi-label">Received</span>
              </div>
              <div class="kpi">
                <span class="kpi-value">{{ formatBytes(metrics.responseBytes) }}</span>
                <span class="kpi-label">Sent</span>
              </div>
            </div>

            <div class="mp-section">
              <div class="panel-subtitle">Responses by status class</div>
              <StatusClassBar :classes="metrics.statusClasses" />
            </div>

            <div class="mp-grid">
              <div class="mp-section">
                <div class="panel-subtitle">Compression</div>
                <template v-if="metrics.compression && metrics.compression.bytesIn > 0">
                  <div class="mp-compress">
                    <span class="mp-compress-pct">{{ formatPct(metrics.compression.savedPct) }}</span>
                    <span class="mp-muted">saved · {{ formatBytes(metrics.compression.bytesIn) }} in, {{ formatBytes(metrics.compression.bytesOut) }} out</span>
                  </div>
                  <div v-if="metrics.compression.byEncoding?.length" class="mp-sublist">
                    <span class="mp-sublabel">Bytes out by encoding</span>
                    <BarList :items="metrics.compression.byEncoding" :format="formatBytes" :limit="5" />
                  </div>
                  <div v-if="metrics.compression.skippedByReason?.length" class="mp-sublist">
                    <span class="mp-sublabel">Responses not compressed, by reason</span>
                    <BarList :items="metrics.compression.skippedByReason" :format="formatNumber" :limit="5" color="var(--text-muted)" />
                  </div>
                </template>
                <p v-else class="mp-muted">No compressed responses. Add a <code class="inline-code">compress</code> middleware to a route.</p>
              </div>

              <div class="mp-section">
                <div class="panel-subtitle">Countries</div>
                <BarList
                  :items="metrics.countries"
                  :format="formatNumber"
                  :label-prefix="countryFlag"
                  empty-text="No country data. The gateway needs a GeoIP database to tag requests."
                />
              </div>

              <div class="mp-section">
                <div class="panel-subtitle">Backend ejections</div>
                <BarList
                  :items="metrics.backendEjections"
                  :format="formatNumber"
                  color="var(--danger-500)"
                  empty-text="No backend has been ejected by passive health checks."
                />
              </div>

              <div v-if="metrics.geoBlockDenied?.length" class="mp-section">
                <div class="panel-subtitle">Geo-blocked requests</div>
                <BarList :items="metrics.geoBlockDenied" :format="formatNumber" :label-prefix="countryFlag" color="var(--warning-500)" />
              </div>
            </div>
          </template>
        </div>
      </div>

      <!-- History -->
      <div class="card">
        <div class="card-header">
          <h2>History</h2>
          <div class="segmented" role="group" aria-label="History range">
            <button v-for="r in ranges" :key="r.value" :class="{ active: range === r.value }" @click="range = r.value">{{ r.label }}</button>
          </div>
        </div>
        <div class="card-body">
          <div v-if="historyError" class="notice notice-danger">{{ historyError }}</div>
          <template v-else>
            <p v-if="history && points.length < 2" class="mp-muted mp-history-note">
              Admin samples metrics every minute; charts fill in as samples accumulate.
            </p>
            <div class="mp-charts">
              <div>
                <div class="panel-subtitle">Request rate (req/s)</div>
                <LineChart :times="times" :series="[{ name: 'req/s', values: points.map(p => p.requestsPerSec), color: 'var(--primary-500)' }]" :format="fmtRate" :markers="restarts" :show-date="longRange" aria-label="Request rate" />
              </div>
              <div>
                <div class="panel-subtitle">Error rate (%)</div>
                <LineChart :times="times" :series="[{ name: 'error rate', values: points.map(p => p.errorRate), color: 'var(--danger-500)' }]" :format="(v: number) => formatPct(v)" :markers="restarts" :show-date="longRange" aria-label="Error rate" />
              </div>
              <div>
                <div class="panel-subtitle">Avg latency (ms)</div>
                <LineChart :times="times" :series="[{ name: 'latency', values: points.map(p => p.avgLatencyMs), color: 'var(--warning-500)' }]" :format="formatMs" :markers="restarts" :show-date="longRange" aria-label="Average latency" />
              </div>
            </div>
            <p v-if="restarts.length" class="mp-muted mp-history-note">Dashed lines mark gateway restarts.</p>
          </template>
        </div>
      </div>

      <!-- Per route -->
      <div v-if="metrics?.routeMetrics?.length" class="card">
        <div class="card-header"><h2>Routes</h2></div>
        <div class="card-body mp-table-body">
          <div class="table-wrapper">
            <table class="panel-table">
              <thead>
                <tr>
                  <th>Route</th>
                  <th class="text-right">Requests</th>
                  <th class="text-right">Error rate</th>
                  <th class="text-right">Avg</th>
                  <th class="text-right">p95</th>
                  <th class="text-right">Upstream</th>
                  <th class="text-right">Sent</th>
                  <th class="text-right" title="Upstream errors replaced by the errorInterceptor">Intercepted</th>
                  <th class="text-right">Compressed</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="rm in metrics.routeMetrics" :key="rm.routeName">
                  <td class="text-mono">{{ rm.routeName }}</td>
                  <td class="text-right">{{ formatNumber(rm.totalRequests) }}</td>
                  <td class="text-right" :class="{ 'mp-danger': rm.errorRate > 5 }">{{ formatPct(rm.errorRate) }}</td>
                  <td class="text-right">{{ formatMs(rm.avgLatencyMs) }}</td>
                  <td class="text-right">{{ formatMs(rm.p95LatencyMs) }}</td>
                  <td class="text-right">{{ formatMs(rm.avgUpstreamMs) }}</td>
                  <td class="text-right">{{ formatBytes(rm.responseBytes) }}</td>
                  <td class="text-right">{{ formatNumber(rm.errorsIntercepted ?? 0) }}</td>
                  <td class="text-right">{{ rm.compressionSavedPct ? formatPct(rm.compressionSavedPct) : '-' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import type { Instance } from '@/api/instances'
import { metricsApi, type HistoryRange, type InstanceMetrics, type MetricsHistory } from '@/api/metrics'
import { apiErrorMessage } from '@/api/errors'
import { useAuthStore } from '@/stores/auth'
import { countryFlag, formatBytes, formatMs, formatNumber, formatPct, formatUptime } from '@/utils/format'
import FeatureDisabled from './FeatureDisabled.vue'
import LineChart from '@/components/charts/LineChart.vue'
import BarList from '@/components/charts/BarList.vue'
import StatusClassBar from '@/components/charts/StatusClassBar.vue'

const props = defineProps<{ instance: Instance }>()
defineEmits<{ edit: [] }>()

const auth = useAuthStore()

const metrics = ref<InstanceMetrics | null>(null)
const loading = ref(false)
const error = ref('')

const ranges: { value: HistoryRange; label: string }[] = [
  { value: '1h', label: '1h' },
  { value: '6h', label: '6h' },
  { value: '24h', label: '24h' },
  { value: '168h', label: '7d' },
]
const range = ref<HistoryRange>('1h')
const history = ref<MetricsHistory | null>(null)
const historyError = ref('')

const points = computed(() => history.value?.points || [])
const times = computed(() => points.value.map((p) => p.at))
const restarts = computed(() => points.value.flatMap((p, i) => (p.restart ? [i] : [])))
const longRange = computed(() => range.value === '24h' || range.value === '168h')

function fmtRate(v: number): string {
  return v >= 10 ? v.toFixed(0) : v.toFixed(2)
}

async function loadMetrics() {
  if (!props.instance.enableMetrics) return
  loading.value = true
  error.value = ''
  try {
    metrics.value = (await metricsApi.getMetrics(props.instance.id)).data
  } catch (err) {
    error.value = apiErrorMessage(err, 'Failed to fetch metrics from the gateway')
    metrics.value = null
  } finally {
    loading.value = false
  }
}

async function loadHistory() {
  if (!props.instance.enableMetrics) return
  historyError.value = ''
  try {
    history.value = (await metricsApi.getHistory(props.instance.id, range.value)).data
  } catch (err) {
    historyError.value = apiErrorMessage(err, 'Failed to load metrics history')
  }
}

function loadAll() {
  loadMetrics()
  loadHistory()
}

let timer: number | undefined
onMounted(() => {
  loadAll()
  timer = window.setInterval(() => {
    if (document.visibilityState === 'visible') loadAll()
  }, 30_000)
})
onUnmounted(() => window.clearInterval(timer))
watch(range, loadHistory)
watch(() => props.instance.enableMetrics, loadAll)
</script>

<style scoped>
.mp {
  display: flex;
  flex-direction: column;
  gap: 24px;
}

.mp-head-right {
  display: flex;
  align-items: center;
  gap: 10px;
}

.mp-muted {
  font-size: 12px;
  color: var(--text-muted);
}

.mp-center {
  display: flex;
  justify-content: center;
  padding: 24px;
}

.mp-section {
  margin-top: 24px;
  min-width: 0;
}

.mp-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
  gap: 0 28px;
}

.mp-compress {
  display: flex;
  align-items: baseline;
  gap: 8px;
  margin-bottom: 10px;
}

.mp-compress-pct {
  font-size: 22px;
  font-weight: 700;
  color: var(--text-primary);
}

.mp-sublist {
  margin-top: 8px;
}

.mp-sublabel {
  display: block;
  font-size: 11px;
  color: var(--text-muted);
  margin-bottom: 4px;
}

.mp-charts {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 24px;
}

.mp-history-note {
  margin-bottom: 12px;
}

.mp-charts + .mp-history-note {
  margin: 12px 0 0;
}

.mp-table-body {
  padding: 0;
}

.mp-danger {
  color: var(--danger-600) !important;
}

.text-right {
  text-align: right;
}
</style>
