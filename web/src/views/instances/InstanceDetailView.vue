<template>
  <div>
    <div v-if="loading" class="loading-page">
      <div class="spinner"></div>
    </div>

    <div v-else-if="loadError" class="error-page">
      <div class="card">
        <div class="empty-state" style="padding: 48px 24px">
          <svg width="48" height="48" fill="none" stroke="currentColor" viewBox="0 0 24 24" style="color: var(--danger-500); margin-bottom: 12px;">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z" />
          </svg>
          <h3>Failed to load instance</h3>
          <p>{{ loadError }}</p>
          <div style="margin-top: 16px; display: flex; gap: 8px;">
            <router-link to="/instances" class="btn btn-secondary">Back to Instances</router-link>
            <button class="btn btn-primary" @click="loadInstance">Retry</button>
          </div>
        </div>
      </div>
    </div>

    <div v-else-if="instance">
      <div class="detail-header">
        <router-link to="/instances" class="back-link">
          <svg width="20" height="20" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 19l-7-7 7-7" />
          </svg>
        </router-link>
        <h1>{{ instance.name }}</h1>
        <span v-if="instance.builtIn" class="badge badge-info">Built-in</span>
        <span :class="['badge', statusBadge(instance.status)]">{{ instance.status }}</span>
        <span
          v-if="instance.reloadEnabled && instance.lastReloadStatus"
          :class="['badge', instance.lastReloadStatus === 'ok' ? 'badge-success' : 'badge-danger']"
          :title="instance.lastReloadMessage || ''"
        >
          {{ instance.lastReloadStatus === 'ok' ? 'reloaded' : 'reload failed' }} {{ relativeTime(instance.lastReloadAt) }}
        </span>
        <div class="header-actions">
          <button v-if="!instance.builtIn" class="btn btn-secondary btn-sm" :disabled="exporting" @click="exportConfig">
            <svg width="14" height="14" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 10v6m0 0l-3-3m3 3l3-3m2 8H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z" />
            </svg>
            Export
          </button>
          <button v-if="auth.isAdmin" class="btn btn-secondary btn-sm" @click="showEdit = true">
            <svg width="14" height="14" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" />
            </svg>
            Edit
          </button>
          <button v-if="auth.isAdmin && !instance.builtIn" class="btn btn-danger btn-sm" @click="handleDelete">
            <svg width="14" height="14" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
            </svg>
            Delete
          </button>
        </div>
      </div>

      <div v-if="!instance.builtIn" class="tabs">
        <button v-for="t in tabs" :key="t.id" :class="['tab', { active: tab === t.id }]" @click="setTab(t.id)">
          {{ t.label }}
          <span v-if="t.off" class="tab-off">off</span>
        </button>
      </div>

      <!-- Overview -->
      <div v-show="tab === 'overview'" class="detail-grid">
        <!-- Sidebar column -->
        <div class="detail-sidebar">
          <div class="card">
            <div class="card-header">
              <h2>Details</h2>
            </div>
            <div class="card-body">
              <dl class="detail-list">
                <div class="detail-item">
                  <dt>Environment</dt>
                  <dd>
                    <span :class="['badge', envBadge(instance.environment)]">{{ instance.environment }}</span>
                  </dd>
                </div>
                <div class="detail-item">
                  <dt>Health Status</dt>
                  <dd>
                    <span :class="['badge', statusBadge(instance.status)]">{{ instance.status }}</span>
                    <span v-if="instance.lastSeen" class="last-seen-text">{{ relativeTime(instance.lastSeen) }}</span>
                  </dd>
                </div>
                <div v-if="!instance.builtIn && instance.endpoint" class="detail-item">
                  <dt>Health Check</dt>
                  <dd>
                    <button class="btn btn-secondary btn-sm" :disabled="checking || !auth.canWrite" @click="checkHealth">
                      {{ checking ? 'Checking...' : 'Check Health' }}
                    </button>
                  </dd>
                </div>
                <div class="detail-item">
                  <dt>Endpoint</dt>
                  <dd class="text-mono dd-wrap">{{ instance.endpoint }}</dd>
                </div>
                <div v-if="!instance.builtIn" class="detail-item">
                  <dt>Health Endpoint</dt>
                  <dd class="text-mono dd-wrap">{{ instance.healthEndpoint || `${trimSlash(instance.endpoint)}/healthz` }}</dd>
                </div>
                <div v-if="instance.region" class="detail-item">
                  <dt>Region</dt>
                  <dd>{{ instance.region }}</dd>
                </div>
                <div v-if="instance.version" class="detail-item">
                  <dt>Gateway Version</dt>
                  <dd>{{ instance.version }}</dd>
                </div>
                <div v-if="instance.description" class="detail-item">
                  <dt>Description</dt>
                  <dd>{{ instance.description }}</dd>
                </div>
                <div v-if="instance.tags?.length" class="detail-item">
                  <dt>Tags</dt>
                  <dd class="tags-list">
                    <span v-for="tag in instance.tags" :key="tag" class="badge badge-info">{{ tag }}</span>
                  </dd>
                </div>
              </dl>
            </div>
          </div>

          <div v-if="!instance.builtIn" class="card">
            <div class="card-header">
              <h2>Integrations</h2>
            </div>
            <div class="card-body">
              <dl class="detail-list">
                <div v-for="f in features" :key="f.label" class="detail-item">
                  <dt>{{ f.label }}</dt>
                  <dd>
                    <span :class="['badge', f.on ? 'badge-success' : 'badge-neutral']">{{ f.on ? 'enabled' : 'off' }}</span>
                    <span v-if="f.on && f.detail" class="last-seen-text">{{ f.detail }}</span>
                  </dd>
                </div>
              </dl>
            </div>
          </div>

          <div v-if="!instance.builtIn" class="card">
            <div class="card-header">
              <h2>Provider Settings</h2>
            </div>
            <div class="card-body">
              <dl class="detail-list">
                <div class="detail-item">
                  <dt>Write Config to Disk</dt>
                  <dd>
                    <button
                      :class="['toggle-btn', { active: instance.writeConfig }]"
                      @click="toggleField('writeConfig', !instance.writeConfig)"
                      :disabled="saving || !auth.isAdmin"
                    >
                      <span class="toggle-slider"></span>
                    </button>
                    <span class="toggle-hint">{{ instance.writeConfig ? 'Enabled' : 'Disabled' }}</span>
                  </dd>
                </div>
                <div class="detail-item">
                  <dt>Include Docker Routes</dt>
                  <dd>
                    <button
                      :class="['toggle-btn', { active: instance.includeDockerRoutes }]"
                      @click="toggleField('includeDockerRoutes', !instance.includeDockerRoutes)"
                      :disabled="saving || !auth.isAdmin"
                    >
                      <span class="toggle-slider"></span>
                    </button>
                    <span class="toggle-hint">{{ instance.includeDockerRoutes ? 'Writes docker-provider.yaml' : 'Disabled' }}</span>
                  </dd>
                </div>
                <p v-if="!auth.isAdmin" class="toggle-hint" style="margin-left: 0">Changing these needs the admin role.</p>
              </dl>
            </div>
          </div>

          <div class="card">
            <div class="card-header">
              <h2>Metadata</h2>
            </div>
            <div class="card-body">
              <dl class="detail-list">
                <div class="detail-item">
                  <dt>ID</dt>
                  <dd class="text-mono">{{ instance.id }}</dd>
                </div>
                <div class="detail-item">
                  <dt>Created</dt>
                  <dd>{{ formatDate(instance.createdAt) }}</dd>
                </div>
                <div class="detail-item">
                  <dt>Updated</dt>
                  <dd>{{ formatDate(instance.updatedAt) }}</dd>
                </div>
              </dl>
            </div>
          </div>
        </div>

        <!-- Main column -->
        <div class="detail-main">
          <template v-if="!instance.builtIn">
            <ReloadCard :instance="instance" @updated="instance = $event" @edit="showEdit = true" />
            <RouteHealthPanel :key="`rh-${instance.id}-${instance.routeHealthEnabled}`" :instance="instance" @edit="showEdit = true" />
            <CompatibilityPanel :instance-id="instance.id" :refresh-key="configVersion" />
          </template>

          <!-- Repository Card -->
          <div v-if="!instance.builtIn && instance.repositoryId" class="card">
            <div class="card-header">
              <h2>Git Repository</h2>
              <button class="btn btn-secondary btn-sm" :disabled="repoSyncing || !auth.canWrite" @click="syncFromRepo">
                {{ repoSyncing ? 'Syncing...' : 'Sync from Repo' }}
              </button>
            </div>
            <div class="card-body">
              <dl class="detail-list">
                <div class="detail-item">
                  <dt>Repository</dt>
                  <dd>
                    <router-link :to="`/repositories/${instance.repositoryId}`" class="link-primary">
                      {{ repoName || `#${instance.repositoryId}` }}
                    </router-link>
                  </dd>
                </div>
                <div v-if="instance.repositoryPath" class="detail-item">
                  <dt>Config Path</dt>
                  <dd class="text-mono">{{ instance.repositoryPath }}</dd>
                </div>
                <div class="detail-item">
                  <dt>Auto-sync</dt>
                  <dd>{{ instance.autoSync ? 'Enabled' : 'Disabled' }}</dd>
                </div>
              </dl>
            </div>
          </div>

          <!-- Docker Status Card (only for built-in Docker provider) -->
          <div v-if="instance.builtIn && dockerStatus" class="card">
            <div class="card-header">
              <h2>Docker Provider</h2>
              <button class="btn btn-secondary btn-sm" :disabled="syncing" @click="triggerSync">
                {{ syncing ? 'Syncing...' : 'Sync Now' }}
              </button>
            </div>
            <div class="card-body">
              <dl class="detail-list">
                <div class="detail-item">
                  <dt>Connection</dt>
                  <dd>
                    <span :class="['badge', dockerStatus.connected ? 'badge-success' : 'badge-danger']">
                      {{ dockerStatus.connected ? 'Connected' : 'Disconnected' }}
                    </span>
                  </dd>
                </div>
                <div class="detail-item">
                  <dt>Swarm Mode</dt>
                  <dd>{{ dockerStatus.swarmMode ? 'Yes' : 'No' }}</dd>
                </div>
                <div class="detail-item">
                  <dt>Discovered Routes</dt>
                  <dd>{{ dockerStatus.routeCount }}</dd>
                </div>
                <div v-if="dockerStatus.lastSync" class="detail-item">
                  <dt>Last Sync</dt>
                  <dd>{{ new Date(dockerStatus.lastSync).toLocaleString() }}</dd>
                </div>
              </dl>
            </div>
          </div>

          <!-- Routes Card -->
          <div class="card">
            <div class="card-header">
              <h2>Routes ({{ instance.routes?.length || 0 }})</h2>
            </div>
            <div class="card-body">
              <div v-if="!instance.routes?.length" class="empty-state" style="padding: 24px">
                <p>No routes attached</p>
              </div>
              <div v-else class="route-list">
                <router-link
                  v-for="route in instance.routes"
                  :key="route.id"
                  :to="`/routes/${route.id}`"
                  class="route-item route-item-link"
                >
                  <div class="route-info">
                    <span class="route-name">{{ route.name }}</span>
                    <span class="route-path text-mono">{{ route.config?.path || '-' }}</span>
                  </div>
                  <div class="route-meta">
                    <span
                      v-for="method in routeMethods(route.config).slice(0, 3)"
                      :key="method"
                      class="badge badge-info"
                    >{{ method }}</span>
                    <span v-if="route.config?.maintenance?.enabled" class="badge badge-warning">maintenance</span>
                    <span :class="['badge', route.config?.enabled !== false ? 'badge-success' : 'badge-neutral']">
                      {{ route.config?.enabled !== false ? 'enabled' : 'disabled' }}
                    </span>
                  </div>
                </router-link>
              </div>
            </div>
          </div>

          <!-- Middlewares Card -->
          <div class="card">
            <div class="card-header">
              <h2>Middlewares ({{ instance.middlewares?.length || 0 }})</h2>
            </div>
            <div class="card-body">
              <div v-if="!instance.middlewares?.length" class="empty-state" style="padding: 24px">
                <p>No middlewares attached</p>
              </div>
              <div v-else class="route-list">
                <router-link
                  v-for="mw in instance.middlewares"
                  :key="mw.id"
                  :to="`/middlewares/${mw.id}`"
                  class="route-item route-item-link"
                >
                  <div class="route-info">
                    <span class="route-name">{{ mw.name }}</span>
                  </div>
                  <span class="badge badge-info">{{ mw.type }}</span>
                </router-link>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Lazily mounted tabs; kept alive once opened. -->
      <template v-if="!instance.builtIn">
        <div v-if="visited.metrics" v-show="tab === 'metrics'">
          <MetricsPanel :instance="instance" @edit="showEdit = true" />
        </div>
        <div v-if="visited.analytics" v-show="tab === 'analytics'">
          <AnalyticsPanel :instance="instance" @edit="showEdit = true" />
        </div>
        <div v-if="visited.gateway" v-show="tab === 'gateway'">
          <GatewayConfigPanel :instance-id="instance.id" />
        </div>
      </template>

      <InstanceFormModal
        :show="showEdit"
        :instance="instance"
        :repositories="repositories"
        @close="showEdit = false"
        @saved="onSaved"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { instancesApi, type Instance } from '@/api/instances'
import { dockerApi, type DockerStatus } from '@/api/docker'
import { repositoriesApi, type Repository } from '@/api/repositories'
import { RELOAD_EVENT_TYPES } from '@/api/events'
import { apiErrorMessage } from '@/api/errors'
import { useAuthStore } from '@/stores/auth'
import { useEventsStore } from '@/stores/events'
import { useNotificationStore } from '@/stores/notification'
import { useConfirm } from '@/composables/useConfirm'
import { downloadText, relativeTime } from '@/utils/format'
import InstanceFormModal from '@/components/InstanceFormModal.vue'
import ReloadCard from '@/components/instance/ReloadCard.vue'
import RouteHealthPanel from '@/components/instance/RouteHealthPanel.vue'
import CompatibilityPanel from '@/components/instance/CompatibilityPanel.vue'
import MetricsPanel from '@/components/instance/MetricsPanel.vue'
import AnalyticsPanel from '@/components/instance/AnalyticsPanel.vue'
import GatewayConfigPanel from '@/components/instance/GatewayConfigPanel.vue'

type TabId = 'overview' | 'metrics' | 'analytics' | 'gateway'

const props = defineProps<{ id: string }>()
const numericId = computed(() => Number(props.id))
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const events = useEventsStore()
const notify = useNotificationStore()
const { confirm } = useConfirm()

const loading = ref(true)
const loadError = ref('')
const syncing = ref(false)
const saving = ref(false)
const checking = ref(false)
const exporting = ref(false)
const instance = ref<Instance | null>(null)
const dockerStatus = ref<DockerStatus | null>(null)
const showEdit = ref(false)
const repoSyncing = ref(false)
const repositories = ref<Repository[]>([])
/** Bumped when the instance's routes or middlewares change, to re-run the compatibility check. */
const configVersion = ref(0)

const TAB_IDS: TabId[] = ['overview', 'metrics', 'analytics', 'gateway']
const initialTab = TAB_IDS.includes(route.query.tab as TabId) ? (route.query.tab as TabId) : 'overview'
const tab = ref<TabId>(initialTab)
const visited = reactive<Record<TabId, boolean>>({ overview: true, metrics: false, analytics: false, gateway: false })
visited[initialTab] = true

const tabs = computed(() => [
  { id: 'overview' as TabId, label: 'Overview', off: false },
  { id: 'metrics' as TabId, label: 'Metrics', off: !instance.value?.enableMetrics },
  { id: 'analytics' as TabId, label: 'Analytics', off: !instance.value?.analyticsEnabled },
  { id: 'gateway' as TabId, label: 'Gateway Config', off: false },
])

function setTab(id: TabId) {
  tab.value = id
  visited[id] = true
  router.replace({ query: { ...route.query, tab: id === 'overview' ? undefined : id } })
}

const features = computed(() => {
  const i = instance.value
  if (!i) return []
  return [
    { label: 'Metrics', on: i.enableMetrics, detail: i.metricsEndpoint || '' },
    { label: 'Reload', on: i.reloadEnabled, detail: i.hasReloadToken ? 'token stored' : 'no token' },
    { label: 'Route Health', on: i.routeHealthEnabled, detail: i.routeHealthEndpoint || '' },
    { label: 'Analytics', on: i.analyticsEnabled, detail: i.analyticsStream || 'goma:analytics' },
  ]
})

const repoName = computed(() => {
  if (!instance.value?.repositoryId) return ''
  return repositories.value.find((r) => r.id === instance.value?.repositoryId)?.name || ''
})

function trimSlash(s: string): string {
  return s.replace(/\/+$/, '')
}

function routeMethods(config: Record<string, any> | undefined): string[] {
  return Array.isArray(config?.methods) ? config!.methods : []
}

function statusBadge(status: string): string {
  const map: Record<string, string> = {
    active: 'badge-success',
    inactive: 'badge-neutral',
    unhealthy: 'badge-danger',
    unknown: 'badge-warning',
  }
  return map[status] || 'badge-neutral'
}

function envBadge(env: string): string {
  const map: Record<string, string> = {
    production: 'badge-danger',
    staging: 'badge-warning',
    development: 'badge-info',
    testing: 'badge-neutral',
  }
  return map[env] || 'badge-neutral'
}

function formatDate(dateStr: string): string {
  return new Date(dateStr).toLocaleString()
}

async function refreshInstance() {
  try {
    instance.value = (await instancesApi.get(numericId.value)).data
  } catch {
    // keep what is shown
  }
}

function onSaved(updated: Instance) {
  instance.value = { ...updated, routes: updated.routes ?? instance.value?.routes, middlewares: updated.middlewares ?? instance.value?.middlewares }
  showEdit.value = false
  refreshInstance()
}

async function handleDelete() {
  if (!instance.value) return
  const ok = await confirm({
    title: 'Delete Instance',
    message: `Are you sure you want to delete "${instance.value.name}"? This action cannot be undone.`,
    confirmText: 'Delete',
    variant: 'danger',
  })
  if (!ok) return
  try {
    await instancesApi.delete(instance.value.id)
    notify.success('Instance deleted')
    router.push('/instances')
  } catch (err) {
    notify.error(apiErrorMessage(err, 'Failed to delete instance'))
  }
}

async function exportConfig() {
  if (!instance.value) return
  exporting.value = true
  try {
    const res = await instancesApi.exportConfig(instance.value.id)
    downloadText(res.data as string, `${instance.value.name}.yaml`)
    notify.success('Config exported')
  } catch (err) {
    notify.error(apiErrorMessage(err, 'Failed to export config'))
  } finally {
    exporting.value = false
  }
}

async function syncFromRepo() {
  if (!instance.value) return
  repoSyncing.value = true
  try {
    await instancesApi.syncRepo(instance.value.id)
    await refreshInstance()
    configVersion.value++
    notify.success('Synced from repository')
  } catch (err) {
    notify.error(apiErrorMessage(err, 'Failed to sync from repository', 'user'))
  } finally {
    repoSyncing.value = false
  }
}

async function checkHealth() {
  if (!instance.value) return
  checking.value = true
  try {
    await instancesApi.checkHealth(instance.value.id)
    await refreshInstance()
    notify.success(`Health: ${instance.value.status}`)
  } catch (err) {
    notify.error(apiErrorMessage(err, 'Health check failed', 'user'))
  } finally {
    checking.value = false
  }
}

async function toggleField(field: 'writeConfig' | 'includeDockerRoutes', value: boolean) {
  if (!instance.value) return
  saving.value = true
  try {
    const res = await instancesApi.patch(instance.value.id, { [field]: value })
    instance.value = { ...res.data, routes: res.data.routes ?? instance.value.routes, middlewares: res.data.middlewares ?? instance.value.middlewares }
  } catch (err) {
    notify.error(apiErrorMessage(err, 'Failed to update setting'))
  } finally {
    saving.value = false
  }
}

async function triggerSync() {
  syncing.value = true
  try {
    await dockerApi.sync()
    const [statusRes, instRes] = await Promise.all([
      dockerApi.status(),
      instancesApi.get(numericId.value),
    ])
    dockerStatus.value = statusRes.data
    instance.value = instRes.data
    notify.success('Docker sync complete')
  } catch (err) {
    notify.error(apiErrorMessage(err, 'Docker sync failed'))
  } finally {
    syncing.value = false
  }
}

async function loadInstance() {
  loading.value = true
  loadError.value = ''
  try {
    const res = await instancesApi.get(numericId.value)
    instance.value = res.data

    if (instance.value?.builtIn) {
      tab.value = 'overview'
      try {
        dockerStatus.value = (await dockerApi.status()).data
      } catch {
        // Docker status not available
      }
    }

    repositoriesApi.list().then((r) => { repositories.value = r.data }).catch(() => {})
  } catch (err) {
    loadError.value = apiErrorMessage(err, 'Could not load instance')
  } finally {
    loading.value = false
  }
}

// Live updates: reload outcomes refresh the reload status; config changes
// for this instance refresh its routes, middlewares and compatibility.
const unsubscribe = events.subscribe((evt) => {
  if (evt.instanceId !== numericId.value) return
  if (RELOAD_EVENT_TYPES.includes(evt.type)) {
    refreshInstance()
    return
  }
  if (['route', 'middleware'].includes(evt.resource) || evt.type === 'config_imported' || evt.type === 'config_synced_from_repo' || evt.type === 'config_copied') {
    refreshInstance()
    configVersion.value++
  }
})

onMounted(loadInstance)
onUnmounted(unsubscribe)
</script>

<style scoped>
/* ─── Header ─── */
.detail-header {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 20px;
  flex-wrap: wrap;
}

.detail-header h1 {
  font-size: 22px;
  font-weight: 700;
  color: var(--text-primary);
  letter-spacing: -0.02em;
}

.back-link {
  display: flex;
  align-items: center;
  color: var(--text-muted);
  transition: color var(--transition);
}

.back-link:hover {
  color: var(--text-secondary);
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
  flex-wrap: wrap;
}

.tab-off {
  margin-left: 6px;
  font-size: 10px;
  font-weight: 600;
  text-transform: uppercase;
  color: var(--text-muted);
}

/* ─── Grid Layout ─── */
.detail-grid {
  display: grid;
  grid-template-columns: 1fr 2fr;
  gap: 24px;
  align-items: start;
}

.detail-sidebar,
.detail-main {
  display: flex;
  flex-direction: column;
  gap: 24px;
  min-width: 0;
}

@media (max-width: 900px) {
  .detail-grid {
    grid-template-columns: 1fr;
  }
}

/* ─── Detail List ─── */
.detail-list {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.detail-item dt {
  font-size: 12px;
  color: var(--text-muted);
  margin-bottom: 2px;
}

.detail-item dd {
  font-size: 14px;
  font-weight: 500;
  color: var(--text-primary);
  display: flex;
  align-items: center;
}

.dd-wrap {
  word-break: break-all;
  font-size: 13px !important;
}

.tags-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 4px;
}

.toggle-hint {
  margin-left: 10px;
  font-size: 12px;
  color: var(--text-muted);
}

.last-seen-text {
  margin-left: 8px;
  font-size: 12px;
  font-weight: 400;
  color: var(--text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* ─── Route / Middleware List ─── */
.route-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.route-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 14px;
  border-radius: var(--radius);
  background: var(--bg-tertiary);
  transition: background var(--transition);
}

.route-item-link {
  text-decoration: none;
  cursor: pointer;
}

.route-item-link:hover {
  background: var(--bg-hover);
}

.route-info {
  display: flex;
  align-items: center;
  gap: 10px;
}

.route-name {
  font-size: 14px;
  font-weight: 500;
  color: var(--text-primary);
}

.route-path {
  font-size: 12px;
  color: var(--text-muted);
}

.route-meta {
  display: flex;
  align-items: center;
  gap: 6px;
}

/* ─── Error Page ─── */
.error-page {
  max-width: 480px;
  margin: 48px auto;
}
</style>
