<template>
  <div>
    <div class="page-header">
      <h1>Instances</h1>
      <button class="btn btn-primary" :disabled="!auth.isAdmin" :title="auth.isAdmin ? '' : 'Needs the admin role'" @click="showCreate = true">
        <svg width="16" height="16" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4v16m8-8H4" />
        </svg>
        New Instance
      </button>
    </div>

    <!-- Loading -->
    <div v-if="loading" class="loading-page">
      <div class="spinner"></div>
    </div>

    <!-- Empty State -->
    <div v-else-if="instances.length === 0" class="card">
      <div class="empty-state">
        <svg width="48" height="48" fill="none" stroke="currentColor" viewBox="0 0 24 24" style="margin: 0 auto 12px;">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M5 12h14M5 12a2 2 0 01-2-2V6a2 2 0 012-2h14a2 2 0 012 2v4a2 2 0 01-2 2M5 12a2 2 0 00-2 2v4a2 2 0 002 2h14a2 2 0 002-2v-4a2 2 0 00-2-2" />
        </svg>
        <h3>No instances</h3>
        <p>Get started by creating a new gateway instance.</p>
        <button class="btn btn-primary" :disabled="!auth.isAdmin" @click="showCreate = true">Create Instance</button>
        <p v-if="!auth.isAdmin" class="text-muted text-sm">Creating instances needs the admin role.</p>
      </div>
    </div>

    <!-- Search + Table -->
    <template v-else>
      <div class="search-bar">
        <svg class="search-icon" width="16" height="16" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <circle cx="11" cy="11" r="8" stroke-width="2" /><path stroke-linecap="round" stroke-width="2" d="m21 21-4.35-4.35" />
        </svg>
        <input
          v-model="search"
          class="form-input search-input"
          placeholder="Search instances..."
        />
      </div>

      <div class="card">
        <div class="table-wrapper">
          <table>
            <thead>
              <tr>
                <th>Name</th>
                <th>Environment</th>
                <th>Endpoint</th>
                <th>Status</th>
                <th>Reload</th>
                <th>Routes</th>
                <th>Middlewares</th>
                <th class="text-right">Actions</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="inst in filteredInstances" :key="inst.id"
              class="cursor-pointer"
              @click="$router.push(`/instances/${inst.id}`)">
                <td>
                  <router-link :to="`/instances/${inst.id}`" class="instance-name-link">
                    {{ inst.name }}
                  </router-link>
                  <span v-if="inst.builtIn" class="badge badge-info" style="margin-left: 6px; font-size: 10px;">Built-in</span>
                </td>
                <td>
                  <span :class="['badge', envBadge(inst.environment)]">{{ inst.environment }}</span>
                </td>
                <td class="text-mono cell-endpoint truncate">{{ inst.endpoint }}</td>
                <td>
                  <span :class="['badge', statusBadge(inst.status)]">{{ inst.status }}</span>
                </td>
                <td>
                  <span v-if="!inst.reloadEnabled" class="text-muted text-sm">off</span>
                  <span
                    v-else-if="inst.lastReloadStatus"
                    :class="['badge', inst.lastReloadStatus === 'ok' ? 'badge-success' : 'badge-danger']"
                    :title="inst.lastReloadMessage || ''"
                  >{{ inst.lastReloadStatus === 'ok' ? 'ok' : 'failed' }} · {{ relativeTime(inst.lastReloadAt) }}</span>
                  <span v-else class="badge badge-neutral">pending</span>
                </td>
                <td>
                  <span class="count-badge">{{ inst.routes?.length || 0 }}</span>
                </td>
                <td>
                  <span class="count-badge">{{ inst.middlewares?.length || 0 }}</span>
                </td>
                <td class="text-right">
                  <div style="display: flex; gap: 6px; justify-content: flex-end">
                    <button v-if="auth.isAdmin" class="btn btn-secondary btn-sm" @click.stop="editInstance(inst)">Edit</button>
                    <button v-if="auth.isAdmin && !inst.builtIn" class="btn btn-danger btn-sm" @click.stop="deleteInstance(inst)">Delete</button>
                  </div>
                </td>
              </tr>
              <tr v-if="filteredInstances.length === 0">
                <td colspan="8" class="text-center text-muted" style="padding: 32px">No matching instances</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </template>

    <InstanceFormModal
      :show="showCreate || !!editing"
      :instance="editing"
      :repositories="repositories"
      @close="closeModal"
      @saved="onSaved"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { instancesApi, type Instance } from '@/api/instances'
import { repositoriesApi, type Repository } from '@/api/repositories'
import { apiErrorMessage } from '@/api/errors'
import { useConfirm } from '@/composables/useConfirm'
import { useAuthStore } from '@/stores/auth'
import { useNotificationStore } from '@/stores/notification'
import { relativeTime } from '@/utils/format'
import InstanceFormModal from '@/components/InstanceFormModal.vue'
import { useEventsStore } from '@/stores/events'
import { RELOAD_EVENT_TYPES } from '@/api/events'

const { confirm } = useConfirm()
const auth = useAuthStore()
const notify = useNotificationStore()

const loading = ref(true)
const instances = ref<Instance[]>([])
const search = ref('')
const showCreate = ref(false)
const editing = ref<Instance | null>(null)
const repositories = ref<Repository[]>([])

function closeModal() {
  showCreate.value = false
  editing.value = null
}

function editInstance(inst: Instance) {
  editing.value = inst
}

async function onSaved() {
  closeModal()
  await fetchInstances()
}

async function deleteInstance(inst: Instance) {
  const confirmed = await confirm({
    title: 'Delete Instance',
    message: `Are you sure you want to delete "${inst.name}"? All routes and middlewares belonging to this instance will also be deleted.`,
    confirmText: 'Delete',
    variant: 'danger',
  })
  if (!confirmed) return
  try {
    await instancesApi.delete(inst.id)
    notify.success('Instance deleted')
    await fetchInstances()
  } catch (err) {
    notify.error(apiErrorMessage(err, 'Failed to delete instance'))
  }
}

async function fetchInstances() {
  loading.value = true
  try {
    const res = await instancesApi.list()
    instances.value = res.data
  } catch {
    // handle error
  } finally {
    loading.value = false
  }
}

const filteredInstances = computed(() => {
  if (!search.value.trim()) return instances.value
  const q = search.value.toLowerCase()
  return instances.value.filter(
    (i) => i.name.toLowerCase().includes(q) || i.environment.toLowerCase().includes(q) || i.endpoint.toLowerCase().includes(q)
  )
})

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

// Keep each row's reload status current as reloads happen.
const events = useEventsStore()
const unsubscribe = events.subscribe(async (evt) => {
  if (!RELOAD_EVENT_TYPES.includes(evt.type) || !evt.instanceId) return
  try {
    const res = await instancesApi.get(evt.instanceId)
    const i = instances.value.findIndex((x) => x.id === evt.instanceId)
    if (i !== -1) instances.value[i] = res.data
  } catch {
    // the next list load catches up
  }
})
onUnmounted(unsubscribe)

onMounted(() => {
  fetchInstances()
  repositoriesApi.list().then(res => { repositories.value = res.data }).catch(() => {})
})
</script>

<style scoped>
.instance-name-link {
  font-weight: 500;
  color: var(--primary-600);
}
.instance-name-link:hover {
  text-decoration: underline;
}

.action-delete:hover {
  color: var(--danger-600);
}

.search-bar {
  position: relative;
  margin-bottom: 16px;
}
.search-icon {
  position: absolute;
  left: 14px;
  top: 50%;
  transform: translateY(-50%);
  color: var(--text-muted);
  pointer-events: none;
}
.search-input {
  padding-left: 38px;
}

.cell-endpoint {
  max-width: 240px;
}

.count-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 28px;
  padding: 2px 8px;
  background: var(--bg-tertiary);
  border-radius: 9999px;
  font-size: 12px;
  font-weight: 600;
  color: var(--text-secondary);
}

</style>
