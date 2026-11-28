<template>
  <div class="gc">
    <div class="notice notice-warning gc-restart">
      <strong>Gateway-level changes need a gateway restart.</strong>
      This is the instance's <code>goma.yml</code>: entry points, providers, monitoring, reload, analytics and Redis.
      The gateway reads it only at startup, so saving here neither reloads nor restarts anything. Download the file,
      put it on the gateway and restart it. Routes and middlewares are separate and apply live.
    </div>

    <div class="card">
      <div class="card-header gc-header">
        <div class="gc-title">
          <h2>goma.yml</h2>
          <span v-if="data" :class="['badge', data.stored ? 'badge-success' : 'badge-neutral']">
            {{ data.stored ? 'Stored' : 'Starter template, not saved' }}
          </span>
          <span v-if="dirty" class="badge badge-warning">Unsaved changes</span>
          <span v-if="data?.gatewayVersion" class="gc-version">Goma Gateway {{ data.gatewayVersion }}</span>
        </div>
        <div class="gc-actions">
          <button class="btn btn-secondary btn-sm" :disabled="busy" @click="download">Download</button>
          <button
            class="btn btn-secondary btn-sm"
            :disabled="busy || !auth.isAdmin"
            :title="auth.isAdmin ? 'Discard the stored config and start from the template' : 'Needs the admin role'"
            @click="resetToTemplate"
          >Reset to template</button>
          <button
            class="btn btn-primary btn-sm"
            :disabled="busy || !auth.isAdmin || !dirty && !!data?.stored"
            :title="auth.isAdmin ? '' : 'Needs the admin role'"
            @click="save"
          >{{ saving ? 'Validating...' : 'Validate & save' }}</button>
        </div>
      </div>
      <div class="card-body">
        <div v-if="loading" class="gc-center"><div class="spinner"></div></div>
        <div v-else-if="loadError" class="notice notice-danger">{{ loadError }}</div>
        <template v-else>
          <p v-if="!auth.isAdmin" class="gc-readonly">Read only: changing the gateway config needs the admin role.</p>
          <p v-else-if="data && !data.stored" class="gc-readonly">
            Generated from this instance's settings. Secrets are left as <code class="inline-code">${VARS}</code> that the gateway expands
            from its environment. Save it to keep your edits.
          </p>

          <div v-if="issues.length" class="gc-issues" :class="issuesFromSave ? 'gc-issues-error' : ''">
            <div class="panel-subtitle">
              {{ issuesFromSave ? 'Not saved: fix these first' : `${issues.length} ${issues.length === 1 ? 'issue' : 'issues'} in the stored config` }}
            </div>
            <div class="issue-list">
              <div v-for="(issue, i) in issues" :key="i" class="issue">
                <span :class="['badge', issue.severity === 'error' ? 'badge-danger' : 'badge-warning']">{{ issue.severity }}</span>
                <span><span v-if="issue.path" class="issue-path">{{ issue.path }}</span><span v-if="issue.path">: </span>{{ issue.message }}</span>
              </div>
            </div>
          </div>

          <CodeEditor v-model="yaml" language="yaml" min-height="420px" :readonly="!auth.isAdmin" />
        </template>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import CodeEditor from '@/components/CodeEditor.vue'
import { gatewayApi, type GatewayConfigResponse } from '@/api/gateway'
import type { ConfigIssue } from '@/api/instances'
import { apiErrorMessage, errorStatus } from '@/api/errors'
import { useAuthStore } from '@/stores/auth'
import { useNotificationStore } from '@/stores/notification'
import { useConfirm } from '@/composables/useConfirm'
import { downloadText } from '@/utils/format'

const props = defineProps<{ instanceId: number }>()

const auth = useAuthStore()
const notify = useNotificationStore()
const { confirm } = useConfirm()

const data = ref<GatewayConfigResponse | null>(null)
const yaml = ref('')
const original = ref('')
const loading = ref(true)
const loadError = ref('')
const saving = ref(false)
const resetting = ref(false)
const downloading = ref(false)
const saveIssues = ref<ConfigIssue[] | null>(null)

const busy = computed(() => saving.value || resetting.value || downloading.value || loading.value)
const dirty = computed(() => yaml.value !== original.value)
const issuesFromSave = computed(() => saveIssues.value !== null)
const issues = computed<ConfigIssue[]>(() => saveIssues.value ?? data.value?.issues ?? [])

function apply(res: GatewayConfigResponse) {
  data.value = res
  yaml.value = res.yaml
  original.value = res.yaml
  saveIssues.value = null
}

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    apply((await gatewayApi.getConfig(props.instanceId)).data)
  } catch (err) {
    loadError.value = apiErrorMessage(err, 'Failed to load the gateway config')
  } finally {
    loading.value = false
  }
}

/** A rejected save returns the issues joined as "path: message; path: message". */
function parseIssues(message: string): ConfigIssue[] {
  if (message.startsWith('Invalid YAML')) return [{ severity: 'error', message }]
  return message
    .split(/;\s+/)
    .filter(Boolean)
    .map((part) => {
      const m = part.match(/^([\w.[\]-]+):\s+(.*)$/)
      return m ? { severity: 'error' as const, path: m[1], message: m[2] } : { severity: 'error' as const, message: part }
    })
}

async function save() {
  saving.value = true
  try {
    apply((await gatewayApi.saveConfig(props.instanceId, yaml.value)).data)
    notify.success('Gateway config saved. Restart the gateway to apply it.')
  } catch (err) {
    if (errorStatus(err) === 400) {
      saveIssues.value = parseIssues(apiErrorMessage(err, 'Validation failed'))
      notify.error('The gateway config has issues and was not saved')
    } else {
      notify.error(apiErrorMessage(err, 'Failed to save the gateway config'))
    }
  } finally {
    saving.value = false
  }
}

async function resetToTemplate() {
  const stored = data.value?.stored
  const ok = await confirm({
    title: 'Reset to template',
    message: stored
      ? 'Delete the stored goma.yml for this instance? The starter template generated from the instance settings is served again.'
      : 'Discard your edits and reload the starter template?',
    confirmText: 'Reset',
    variant: 'danger',
  })
  if (!ok) return
  resetting.value = true
  try {
    if (stored) await gatewayApi.resetConfig(props.instanceId)
    apply((await gatewayApi.template(props.instanceId)).data)
    if (stored) notify.success('Gateway config reset to the template')
  } catch (err) {
    notify.error(apiErrorMessage(err, 'Failed to reset the gateway config'))
  } finally {
    resetting.value = false
  }
}

async function download() {
  if (dirty.value) {
    const ok = await confirm({
      title: 'Unsaved changes',
      message: 'Download serves the stored config (or the template), not your unsaved edits. Download anyway?',
      confirmText: 'Download',
      variant: 'warning',
    })
    if (!ok) return
  }
  downloading.value = true
  try {
    const res = await gatewayApi.download(props.instanceId)
    downloadText(String(res.data), 'goma.yml', 'application/yaml')
  } catch (err) {
    notify.error(apiErrorMessage(err, 'Failed to download goma.yml'))
  } finally {
    downloading.value = false
  }
}

onMounted(load)
watch(() => props.instanceId, load)
</script>

<style scoped>
.gc {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.gc-restart strong {
  display: block;
  margin-bottom: 2px;
}

.gc-header {
  flex-wrap: wrap;
  gap: 10px;
}

.gc-title {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.gc-version {
  font-size: 12px;
  color: var(--text-muted);
}

.gc-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.gc-center {
  display: flex;
  justify-content: center;
  padding: 32px;
}

.gc-readonly {
  font-size: 13px;
  color: var(--text-muted);
  margin-bottom: 12px;
}

.gc-issues {
  padding: 12px 14px;
  border: 1px solid var(--warning-500);
  border-radius: var(--radius);
  margin-bottom: 12px;
}

.gc-issues-error {
  border-color: var(--danger-500);
  background: var(--danger-50);
}
</style>
