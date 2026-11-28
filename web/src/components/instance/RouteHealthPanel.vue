<template>
  <div class="card">
    <div class="card-header">
      <h2>Route Health</h2>
      <div v-if="instance.routeHealthEnabled" class="rh-actions">
        <span v-if="health" class="rh-checked">checked {{ relativeTime(health.checkedAt) }}</span>
        <button class="btn btn-secondary btn-sm" :disabled="loading" @click="load">
          {{ loading ? 'Checking...' : 'Refresh' }}
        </button>
      </div>
    </div>
    <div class="card-body">
      <FeatureDisabled
        v-if="!instance.routeHealthEnabled"
        title="Route health is off"
        :can-enable="auth.isAdmin"
        @enable="$emit('edit')"
      >
        Set <code>gateway.monitoring.enableRouteHealthCheck: true</code> on the gateway so it serves
        <code>/healthz/routes</code>, then enable route health in the instance settings.
      </FeatureDisabled>

      <div v-else-if="loading && !health" class="rh-center"><div class="spinner"></div></div>
      <div v-else-if="error" class="notice notice-danger">{{ error }}</div>

      <template v-else-if="health">
        <div class="rh-summary">
          <span :class="['badge', statusBadge(health.status)]">{{ health.status }}</span>
          <span class="rh-counts">
            <strong>{{ health.healthy }}</strong> healthy ·
            <strong :class="{ 'rh-bad': health.unhealthy > 0 }">{{ health.unhealthy }}</strong> unhealthy
          </span>
          <span v-if="health.gatewayStatus" class="rh-gateway">gateway: {{ health.gatewayStatus }}</span>
        </div>
        <p v-if="!routes.length" class="rh-empty">
          No routes report a health check. The gateway lists routes here once they have a <code class="inline-code">healthCheck</code> configured.
        </p>
        <div v-else class="rh-list">
          <div v-for="r in routes" :key="r.name" class="rh-row">
            <span :class="['rh-dot', isHealthy(r.status) ? 'rh-dot-ok' : 'rh-dot-bad']"></span>
            <span class="rh-name">{{ r.name }}</span>
            <span class="rh-status">{{ r.status }}</span>
            <span v-if="r.error" class="rh-error" :title="r.error">{{ r.error }}</span>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { instancesApi, type Instance, type RouteHealth } from '@/api/instances'
import { apiErrorMessage } from '@/api/errors'
import { useAuthStore } from '@/stores/auth'
import { relativeTime } from '@/utils/format'
import FeatureDisabled from './FeatureDisabled.vue'

const props = defineProps<{ instance: Instance }>()
defineEmits<{ edit: [] }>()

const auth = useAuthStore()
const health = ref<RouteHealth | null>(null)
const loading = ref(false)
const error = ref('')

// Unhealthy routes first.
const routes = computed(() =>
  [...(health.value?.routes || [])].sort((a, b) => Number(isHealthy(a.status)) - Number(isHealthy(b.status)) || a.name.localeCompare(b.name))
)

function isHealthy(status: string): boolean {
  return status === 'healthy' || status === 'ok' || status === 'up'
}

function statusBadge(s: string): string {
  return s === 'healthy' ? 'badge-success' : s === 'degraded' ? 'badge-warning' : 'badge-danger'
}

async function load() {
  if (!props.instance.routeHealthEnabled) return
  loading.value = true
  error.value = ''
  try {
    const res = await instancesApi.routeHealth(props.instance.id)
    health.value = res.data
  } catch (err) {
    error.value = apiErrorMessage(err, 'Could not read route health from the gateway')
  } finally {
    loading.value = false
  }
}

onMounted(load)
watch(() => props.instance.routeHealthEnabled, load)
</script>

<style scoped>
.rh-actions {
  display: flex;
  align-items: center;
  gap: 10px;
}

.rh-checked {
  font-size: 12px;
  color: var(--text-muted);
}

.rh-center {
  display: flex;
  justify-content: center;
  padding: 16px;
}

.rh-summary {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  margin-bottom: 14px;
  font-size: 13px;
  color: var(--text-secondary);
}

.rh-bad {
  color: var(--danger-600);
}

.rh-gateway {
  color: var(--text-muted);
  font-size: 12px;
}

.rh-empty {
  font-size: 13px;
  color: var(--text-muted);
}

.rh-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.rh-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  background: var(--bg-tertiary);
  border-radius: var(--radius-sm);
  font-size: 13px;
  min-width: 0;
}

.rh-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

.rh-dot-ok {
  background: var(--success-500);
}

.rh-dot-bad {
  background: var(--danger-500);
}

.rh-name {
  font-weight: 500;
  color: var(--text-primary);
}

.rh-status {
  color: var(--text-muted);
  font-size: 12px;
}

.rh-error {
  margin-left: auto;
  color: var(--danger-600);
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 50%;
}
</style>
