<template>
  <Modal :show="show" :title="instance ? 'Edit Instance' : 'New Instance'" @close="$emit('close')">
    <form @submit.prevent="handleSubmit">
      <div class="modal-body inst-form">
        <div v-if="!auth.isAdmin" class="form-notice form-notice-warning">
          Creating and editing instances needs the admin role. You can review the settings, but saving will be refused.
        </div>

        <div class="form-group">
          <label class="form-label" for="if-name">Name</label>
          <input id="if-name" v-model="form.name" class="form-input" required minlength="2" placeholder="my-gateway" :disabled="instance?.builtIn" />
        </div>
        <div class="form-grid">
          <div class="form-group">
            <label class="form-label" for="if-env">Environment</label>
            <select id="if-env" v-model="form.environment" class="form-select">
              <option value="development">Development</option>
              <option value="staging">Staging</option>
              <option value="production">Production</option>
              <option value="testing">Testing</option>
            </select>
          </div>
          <div class="form-group">
            <label class="form-label" for="if-region">Region</label>
            <input id="if-region" v-model="form.region" class="form-input" placeholder="us-east-1" />
          </div>
        </div>
        <div class="form-group">
          <label class="form-label" for="if-endpoint">Endpoint</label>
          <input id="if-endpoint" v-model="form.endpoint" class="form-input" required placeholder="https://gateway.example.com" />
          <span class="form-hint">Base URL of the gateway. Health, metrics, reload and route health default to paths under it.</span>
        </div>
        <div class="form-grid">
          <div class="form-group">
            <label class="form-label" for="if-health">Health Endpoint</label>
            <input id="if-health" v-model="form.healthEndpoint" class="form-input" placeholder="Defaults to endpoint/healthz" />
          </div>
          <div class="form-group">
            <label class="form-label" for="if-version">Gateway Version</label>
            <input id="if-version" v-model="form.version" class="form-input" placeholder="1.2.2" />
            <span class="form-hint">For reference only. Admin targets Goma Gateway 1.x.</span>
          </div>
        </div>
        <div class="form-group">
          <label class="form-label" for="if-desc">Description</label>
          <input id="if-desc" v-model="form.description" class="form-input" placeholder="Optional description" />
        </div>
        <div class="form-group">
          <label class="form-label" for="if-tags">Tags</label>
          <input id="if-tags" v-model="tagsText" class="form-input" placeholder="edge, eu (comma-separated)" />
        </div>

        <!-- Metrics -->
        <div class="form-section-divider">
          <span class="form-section-title">Metrics</span>
        </div>
        <div class="form-group">
          <label class="form-label form-label-inline" for="if-metrics">
            <input id="if-metrics" type="checkbox" v-model="form.enableMetrics" class="form-checkbox" />
            Enable Metrics
          </label>
          <span class="form-hint">Scrape the gateway's Prometheus metrics. Gateway side: <code>gateway.monitoring.enableMetrics: true</code>.</span>
        </div>
        <template v-if="form.enableMetrics">
          <div class="form-group">
            <label class="form-label" for="if-metrics-endpoint">Metrics Endpoint</label>
            <input id="if-metrics-endpoint" v-model="form.metricsEndpoint" class="form-input" placeholder="Defaults to endpoint/metrics" />
          </div>
          <div class="form-grid">
            <div class="form-group">
              <label class="form-label" for="if-metrics-auth-type">Auth Type</label>
              <select id="if-metrics-auth-type" v-model="form.metricsAuthType" class="form-select">
                <option value="">None</option>
                <option value="basic">Basic Auth</option>
                <option value="bearer">Bearer Token</option>
                <option value="header">Custom Header</option>
              </select>
            </div>
            <div v-if="form.metricsAuthType" class="form-group">
              <label class="form-label" for="if-metrics-auth-value">Auth Value</label>
              <input
                id="if-metrics-auth-value"
                v-model="form.metricsAuthValue"
                class="form-input"
                type="password"
                autocomplete="new-password"
                :placeholder="instance?.hasMetricsAuth ? 'Stored (leave blank to keep)' : (form.metricsAuthType === 'basic' ? 'user:password' : 'token')"
              />
            </div>
          </div>
        </template>

        <!-- Reload -->
        <div class="form-section-divider">
          <span class="form-section-title">Reload</span>
        </div>
        <div class="form-group">
          <label class="form-label form-label-inline" for="if-reload">
            <input id="if-reload" type="checkbox" v-model="form.reloadEnabled" class="form-checkbox" />
            Reload the gateway after each config change
          </label>
          <span class="form-hint">
            Changes apply at once instead of on the next provider poll. Gateway side: <code>gateway.reload.enabled: true</code>
            with a <code>token</code>. The gateway only registers its reload endpoint when a token is set.
          </span>
        </div>
        <template v-if="form.reloadEnabled">
          <div class="form-group">
            <label class="form-label" for="if-reload-url">Reload URL</label>
            <input id="if-reload-url" v-model="form.reloadUrl" class="form-input" placeholder="Defaults to endpoint/gateway/reload" />
          </div>
          <SecretField
            id="if-reload-token"
            v-model="form.reloadToken"
            v-model:clear="form.clearReloadToken"
            label="Reload Token"
            :stored="!!instance?.hasReloadToken"
            placeholder="The gateway's gateway.reload.token"
            :error="reloadTokenMissing ? 'A token is required when reload is enabled.' : ''"
          />
        </template>

        <!-- Route health -->
        <div class="form-section-divider">
          <span class="form-section-title">Route Health</span>
        </div>
        <div class="form-group">
          <label class="form-label form-label-inline" for="if-rh">
            <input id="if-rh" type="checkbox" v-model="form.routeHealthEnabled" class="form-checkbox" />
            Show live per-route health
          </label>
          <span class="form-hint">Reads the gateway's <code>/healthz/routes</code>. Gateway side: <code>gateway.monitoring.enableRouteHealthCheck: true</code>.</span>
        </div>
        <div v-if="form.routeHealthEnabled" class="form-group">
          <label class="form-label" for="if-rh-endpoint">Route Health Endpoint</label>
          <input id="if-rh-endpoint" v-model="form.routeHealthEndpoint" class="form-input" placeholder="Defaults to endpoint/healthz/routes" />
        </div>

        <!-- Analytics -->
        <div class="form-section-divider">
          <span class="form-section-title">Analytics</span>
        </div>
        <div class="form-group">
          <label class="form-label form-label-inline" for="if-analytics">
            <input id="if-analytics" type="checkbox" v-model="form.analyticsEnabled" class="form-checkbox" />
            Read request analytics
          </label>
          <span class="form-hint">
            Reads the Redis stream the gateway writes request events to. Gateway side: <code>gateway.analytics.enabled: true</code>
            and a <code>gateway.redis</code> connection that Admin can reach too.
          </span>
        </div>
        <template v-if="form.analyticsEnabled">
          <SecretField
            id="if-analytics-redis"
            v-model="form.analyticsRedisUrl"
            v-model:clear="form.clearAnalyticsRedis"
            label="Redis URL"
            :stored="!!instance?.hasAnalyticsRedis"
            placeholder="redis://:password@redis:6379/0"
            :error="redisMissing ? 'A Redis URL is required when analytics is enabled.' : ''"
          />
          <div class="form-grid">
            <div class="form-group">
              <label class="form-label" for="if-analytics-stream">Stream</label>
              <input id="if-analytics-stream" v-model="form.analyticsStream" class="form-input" placeholder="goma:analytics" />
              <span class="form-hint">Matches <code>gateway.analytics.stream</code>.</span>
            </div>
            <div class="form-group">
              <label class="form-label" for="if-analytics-gw">Gateway ID</label>
              <input id="if-analytics-gw" v-model="form.analyticsGatewayId" class="form-input" placeholder="All gateways on the stream" />
              <span class="form-hint">Set when several gateways share a stream (<code>gateway.analytics.gatewayId</code>).</span>
            </div>
          </div>
        </template>

        <!-- Repository -->
        <div class="form-section-divider">
          <span class="form-section-title">Git Repository</span>
        </div>
        <div class="form-group">
          <label class="form-label" for="if-repo">Repository</label>
          <select id="if-repo" v-model="form.repositoryId" class="form-select">
            <option :value="null">None</option>
            <option v-for="r in repositories" :key="r.id" :value="r.id">{{ r.name }} ({{ r.branch }})</option>
          </select>
        </div>
        <template v-if="form.repositoryId">
          <div class="form-group">
            <label class="form-label" for="if-repo-path">Config Path</label>
            <input id="if-repo-path" v-model="form.repositoryPath" class="form-input" placeholder="e.g. production/gateway-1" />
            <span class="form-hint">Path within the repository where YAML configs are stored</span>
          </div>
          <div class="form-group">
            <label class="form-label form-label-inline" for="if-auto-sync">
              <input id="if-auto-sync" type="checkbox" v-model="form.autoSync" class="form-checkbox" />
              Auto-sync on push
            </label>
            <span class="form-hint">Import configs when the repository's webhook reports a push. The repository needs a webhook secret.</span>
          </div>
        </template>

        <div v-if="submitError" class="form-error">{{ submitError }}</div>
      </div>
      <div class="modal-footer">
        <button type="button" class="btn btn-secondary" @click="$emit('close')">Cancel</button>
        <button type="submit" class="btn btn-primary" :disabled="saving">
          {{ saving ? 'Saving...' : (instance ? 'Update' : 'Create') }}
        </button>
      </div>
    </form>
  </Modal>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import Modal from '@/components/Modal.vue'
import SecretField from '@/components/SecretField.vue'
import { instancesApi, type Instance, type InstanceCreateRequest } from '@/api/instances'
import type { Repository } from '@/api/repositories'
import { apiErrorMessage } from '@/api/errors'
import { useAuthStore } from '@/stores/auth'
import { useNotificationStore } from '@/stores/notification'

const props = defineProps<{
  show: boolean
  /** The instance to edit; null to create one. */
  instance: Instance | null
  repositories: Repository[]
}>()

const emit = defineEmits<{
  close: []
  saved: [instance: Instance]
}>()

const auth = useAuthStore()
const notify = useNotificationStore()
const saving = ref(false)
const submitError = ref('')
const tagsText = ref('')

type FormState = Required<Omit<InstanceCreateRequest, 'tags' | 'writeConfig' | 'includeDockerRoutes'>>

function blank(): FormState {
  return {
    name: '',
    environment: 'development',
    description: '',
    endpoint: '',
    region: '',
    healthEndpoint: '',
    version: '',
    enableMetrics: false,
    metricsEndpoint: '',
    metricsAuthType: '',
    metricsAuthValue: '',
    repositoryId: null,
    repositoryPath: '',
    autoSync: false,
    reloadEnabled: false,
    reloadUrl: '',
    reloadToken: '',
    clearReloadToken: false,
    routeHealthEnabled: false,
    routeHealthEndpoint: '',
    analyticsEnabled: false,
    analyticsRedisUrl: '',
    clearAnalyticsRedis: false,
    analyticsStream: '',
    analyticsGatewayId: '',
  }
}

const form = reactive<FormState>(blank())

function load(inst: Instance | null) {
  Object.assign(form, blank())
  submitError.value = ''
  tagsText.value = ''
  if (!inst) return
  Object.assign(form, {
    name: inst.name,
    environment: inst.environment,
    description: inst.description || '',
    endpoint: inst.endpoint,
    region: inst.region || '',
    healthEndpoint: inst.healthEndpoint || '',
    version: inst.version || '',
    enableMetrics: inst.enableMetrics,
    metricsEndpoint: inst.metricsEndpoint || '',
    metricsAuthType: inst.metricsAuthType || '',
    repositoryId: inst.repositoryId ?? null,
    repositoryPath: inst.repositoryPath || '',
    autoSync: inst.autoSync,
    reloadEnabled: inst.reloadEnabled,
    reloadUrl: inst.reloadUrl || '',
    routeHealthEnabled: inst.routeHealthEnabled,
    routeHealthEndpoint: inst.routeHealthEndpoint || '',
    analyticsEnabled: inst.analyticsEnabled,
    analyticsStream: inst.analyticsStream || '',
    analyticsGatewayId: inst.analyticsGatewayId || '',
  })
  tagsText.value = (inst.tags || []).join(', ')
}

watch(
  () => [props.show, props.instance] as const,
  ([show]) => {
    if (show) load(props.instance)
  },
  { immediate: true }
)

/** A secret is usable when one is typed, or one is stored and not being cleared. */
function hasSecret(typed: string, stored: boolean, clear: boolean): boolean {
  return typed.trim() !== '' || (stored && !clear)
}

const reloadTokenMissing = computed(
  () => form.reloadEnabled && !hasSecret(form.reloadToken, !!props.instance?.hasReloadToken, form.clearReloadToken)
)
const redisMissing = computed(
  () => form.analyticsEnabled && !hasSecret(form.analyticsRedisUrl, !!props.instance?.hasAnalyticsRedis, form.clearAnalyticsRedis)
)

function payload(): InstanceCreateRequest {
  const body: InstanceCreateRequest = {
    ...form,
    tags: tagsText.value.split(',').map((t) => t.trim()).filter(Boolean),
  }
  // Blank secrets keep the stored value, so leave them out entirely.
  if (!body.metricsAuthValue) delete body.metricsAuthValue
  if (!body.reloadToken || body.clearReloadToken) delete body.reloadToken
  if (!body.analyticsRedisUrl || body.clearAnalyticsRedis) delete body.analyticsRedisUrl
  if (!body.clearReloadToken) delete body.clearReloadToken
  if (!body.clearAnalyticsRedis) delete body.clearAnalyticsRedis
  return body
}

async function handleSubmit() {
  submitError.value = ''
  if (reloadTokenMissing.value || redisMissing.value) {
    submitError.value = 'Fix the highlighted fields first.'
    return
  }
  saving.value = true
  try {
    const res = props.instance
      ? await instancesApi.update(props.instance.id, payload())
      : await instancesApi.create(payload())
    notify.success(props.instance ? 'Instance updated' : 'Instance created')
    emit('saved', res.data)
  } catch (err) {
    submitError.value = apiErrorMessage(err, props.instance ? 'Failed to update instance' : 'Failed to create instance')
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.inst-form {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.inst-form .form-group {
  margin-bottom: 12px;
}

.form-section-divider {
  padding-top: 12px;
  margin-bottom: 8px;
  border-top: 1px solid var(--border-secondary);
}

.form-section-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-muted);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.form-label-inline {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
}

.form-checkbox {
  width: 16px;
  height: 16px;
  accent-color: var(--primary-600);
  cursor: pointer;
}

.form-hint {
  display: block;
  font-size: 11px;
  color: var(--text-muted);
  margin-top: 2px;
  line-height: 1.5;
}

.form-hint code {
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  font-size: 11px;
  background: var(--bg-tertiary);
  padding: 0 4px;
  border-radius: 4px;
  color: var(--text-secondary);
}

.form-notice {
  font-size: 13px;
  padding: 10px 12px;
  border-radius: var(--radius);
  margin-bottom: 12px;
}

.form-notice-warning {
  background: var(--warning-50);
  color: var(--warning-600);
}
</style>
