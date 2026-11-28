<template>
  <div class="card">
    <div class="card-header">
      <h2>Reload</h2>
      <button
        v-if="instance.reloadEnabled"
        class="btn btn-secondary btn-sm"
        :disabled="reloading || !auth.canWrite"
        :title="auth.canWrite ? 'Ask the gateway to reload its providers now' : 'Your role cannot reload gateways'"
        @click="reloadNow"
      >
        <svg width="14" height="14" fill="none" stroke="currentColor" viewBox="0 0 24 24" :class="{ spin: reloading }">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15" />
        </svg>
        {{ reloading ? 'Reloading...' : 'Reload now' }}
      </button>
    </div>
    <div class="card-body">
      <FeatureDisabled
        v-if="!instance.reloadEnabled"
        title="Reload is off"
        :can-enable="auth.isAdmin"
        @enable="$emit('edit')"
      >
        Config changes reach this gateway on its next provider poll or file event. To apply them at once,
        set <code>gateway.reload.enabled: true</code> and a <code>token</code> on the gateway, then enable reload
        here with the same token.
      </FeatureDisabled>
      <dl v-else class="reload-list">
        <div class="reload-item">
          <dt>Last reload</dt>
          <dd>
            <span :class="['badge', badge.cls]">{{ badge.label }}</span>
            <span v-if="instance.lastReloadAt" class="reload-time" :title="new Date(instance.lastReloadAt).toLocaleString()">
              {{ relativeTime(instance.lastReloadAt) }}
            </span>
          </dd>
        </div>
        <div v-if="instance.lastReloadMessage" class="reload-item">
          <dt>{{ instance.lastReloadStatus === 'error' ? 'Error' : 'Result' }}</dt>
          <dd :class="['reload-msg', { 'reload-msg-error': instance.lastReloadStatus === 'error' }]">{{ instance.lastReloadMessage }}</dd>
        </div>
        <div class="reload-item">
          <dt>Reload URL</dt>
          <dd class="text-mono reload-url">{{ instance.reloadUrl || `${instance.endpoint.replace(/\/$/, '')}/gateway/reload` }}</dd>
        </div>
        <div v-if="!instance.hasReloadToken" class="notice notice-warning">
          No reload token is stored. The gateway only registers its reload endpoint with a token.
        </div>
        <p class="reload-hint">Admin also reloads the gateway automatically, debounced, after every config change.</p>
      </dl>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { instancesApi, type Instance } from '@/api/instances'
import { apiErrorMessage } from '@/api/errors'
import { useAuthStore } from '@/stores/auth'
import { useNotificationStore } from '@/stores/notification'
import { relativeTime } from '@/utils/format'
import FeatureDisabled from './FeatureDisabled.vue'

const props = defineProps<{ instance: Instance }>()
const emit = defineEmits<{ updated: [instance: Instance]; edit: [] }>()

const auth = useAuthStore()
const notify = useNotificationStore()
const reloading = ref(false)

const badge = computed(() => {
  switch (props.instance.lastReloadStatus) {
    case 'ok':
      return { cls: 'badge-success', label: 'Reloaded' }
    case 'error':
      return { cls: 'badge-danger', label: 'Failed' }
    default:
      return { cls: 'badge-neutral', label: 'Not yet' }
  }
})

async function refresh() {
  try {
    const res = await instancesApi.get(props.instance.id)
    emit('updated', res.data)
  } catch {
    // keep the current view
  }
}

async function reloadNow() {
  reloading.value = true
  try {
    const res = await instancesApi.reload(props.instance.id)
    notify.success(`Gateway reloaded: ${res.data.routes} routes in ${res.data.durationMs}ms`)
  } catch (err) {
    // A 502 carries the gateway's refusal or the connection error.
    notify.error(apiErrorMessage(err, 'Reload failed: the gateway did not answer', 'user'))
  } finally {
    reloading.value = false
    refresh()
  }
}
</script>

<style scoped>
.reload-list {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.reload-item dt {
  font-size: 12px;
  color: var(--text-muted);
  margin-bottom: 2px;
}

.reload-item dd {
  font-size: 14px;
  font-weight: 500;
  color: var(--text-primary);
  display: flex;
  align-items: center;
  gap: 8px;
}

.reload-time {
  font-size: 12px;
  font-weight: 400;
  color: var(--text-muted);
}

.reload-msg {
  font-size: 13px !important;
  word-break: break-word;
}

.reload-msg-error {
  color: var(--danger-600) !important;
}

.reload-url {
  font-size: 12px !important;
  word-break: break-all;
}

.reload-hint {
  font-size: 12px;
  color: var(--text-muted);
}

.spin {
  animation: spin 0.8s linear infinite;
}
</style>
