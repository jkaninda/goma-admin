<template>
  <Modal
    :show="show"
    :title="route ? 'Edit Route' : 'New Route'"
    size="xl"
    @close="emit('close')"
  >
    <div class="modal-body">
      <div class="tabs mode-tabs">
        <button :class="['tab', { active: tab === 'form' }]" @click="switchTab('form')">Form</button>
        <button :class="['tab', { active: tab === 'yaml' }]" @click="switchTab('yaml')">YAML</button>
      </div>

      <IssueList :issues="allIssues" :gateway-version="gatewayVersion" prefix="config." />

      <!-- ── Form ── -->
      <template v-if="tab === 'form'">
        <div v-if="uncovered.length" class="cf-note">
          Kept as-is, edit in YAML:
          <code v-for="k in uncovered" :key="k">{{ k }} </code>
        </div>

        <!-- Basics -->
        <FormSection title="Basics" :summary="config.path ? String(config.path) : ''" :issue-count="count('path') + count('enabled') + nameIssues.length" default-open>
          <div class="sf-grid">
            <div class="sf-field">
              <label class="form-label sf-label-block">Name<span class="sf-req">*</span></label>
              <input v-model="formName" :class="['form-input', { 'sf-invalid': nameIssues.length }]" placeholder="my-api-route" />
              <p v-for="(m, i) in nameIssues" :key="i" class="sf-issue error">{{ m }}</p>
            </div>
            <div class="sf-field">
              <label class="form-label sf-label-block">Path<span class="sf-req">*</span><code class="sf-key">path</code></label>
              <input
                :class="['form-input', 'sf-mono', { 'sf-invalid': hasErr('path') }]"
                :value="text('path')"
                placeholder="/api/*"
                @input="setTop('path', ev($event) || undefined)"
              />
              <Issues :list="at('path')" />
            </div>
            <div class="sf-field sf-wide">
              <div class="sf-toggle-row">
                <button type="button" :class="['toggle-btn', { active: config.enabled !== false }]" @click="setTop('enabled', config.enabled === false)">
                  <span class="toggle-slider"></span>
                </button>
                <span class="sf-label">Enabled <code class="sf-key">enabled</code></span>
              </div>
              <Issues :list="at('enabled')" />
            </div>
          </div>
        </FormSection>

        <!-- Matching -->
        <FormSection title="Matching" :summary="matchingSummary" :issue-count="count('hosts') + count('methods') + count('priority') + count('rewrite')" default-open>
          <div class="sf-grid">
            <div class="sf-field sf-wide">
              <label class="form-label sf-label-block">Hosts<code class="sf-key">hosts</code></label>
              <TagInput
                :model-value="list('hosts')"
                split-on-space
                placeholder="api.example.com (Enter, space or comma to add)"
                :invalid="hasErr('hosts')"
                @update:model-value="v => setTop('hosts', v)"
              />
              <p class="form-hint">Empty matches any host.</p>
              <Issues :list="at('hosts', true)" />
            </div>
            <div class="sf-field sf-wide">
              <label class="form-label sf-label-block">Methods<code class="sf-key">methods</code></label>
              <div class="sf-checks">
                <label v-for="m in HTTP_METHODS" :key="m" class="checkbox-label">
                  <input type="checkbox" :checked="methods.includes(m)" @change="toggleMethod(m, evChecked($event))" />
                  {{ m }}
                </label>
              </div>
              <p class="form-hint">None checked allows every method.</p>
              <Issues :list="at('methods', true)" />
            </div>
            <div class="sf-field">
              <label class="form-label sf-label-block">Rewrite<code class="sf-key">rewrite</code></label>
              <input
                :class="['form-input', 'sf-mono', { 'sf-invalid': hasErr('rewrite') }]"
                :value="text('rewrite')"
                placeholder="/"
                @input="setTop('rewrite', ev($event) || undefined)"
              />
              <p class="form-hint">Replaces the matched path prefix, e.g. /cart → /.</p>
              <Issues :list="at('rewrite')" />
            </div>
            <div class="sf-field">
              <label class="form-label sf-label-block">Priority<code class="sf-key">priority</code></label>
              <input
                type="number"
                :class="['form-input', { 'sf-invalid': hasErr('priority') }]"
                :value="text('priority')"
                placeholder="0"
                @input="setNumber('priority', ev($event))"
              />
              <p class="form-hint">Higher-priority routes are matched first.</p>
              <Issues :list="at('priority')" />
            </div>
          </div>
        </FormSection>

        <!-- Upstream -->
        <FormSection title="Upstream" :summary="upstreamSummary" :issue-count="count('target') + count('backends')" default-open>
          <div class="tabs upstream-tabs">
            <button :class="['tab', { active: upstreamMode === 'target' }]" @click="setUpstreamMode('target')">Single target</button>
            <button :class="['tab', { active: upstreamMode === 'backends' }]" @click="setUpstreamMode('backends')">Backends &amp; canary</button>
          </div>
          <div v-if="upstreamMode === 'target'" class="form-group">
            <label class="form-label sf-label-block">Target<span class="sf-req">*</span><code class="sf-key">target</code></label>
            <input
              :class="['form-input', 'sf-mono', { 'sf-invalid': hasErr('target') }]"
              :value="text('target')"
              placeholder="http://backend:8080"
              @input="setTop('target', ev($event) || undefined)"
            />
            <Issues :list="at('target')" />
          </div>
          <template v-else>
            <div v-if="config.target" class="cf-note">
              <code>target</code> is also set ({{ config.target }}).
              <button type="button" class="btn btn-ghost btn-sm" @click="setTop('target', undefined)">Remove it</button>
            </div>
            <Issues :list="at('target')" />
            <BackendsEditor
              :model-value="config.backends"
              :issues="activeIssues"
              @update:model-value="v => setTop('backends', v)"
            />
          </template>
        </FormSection>

        <!-- Middlewares -->
        <FormSection title="Middlewares" :summary="middlewareNames.length ? middlewareNames.join(' → ') : 'none'" :issue-count="count('middlewares')" :default-open="middlewareNames.length > 0">
          <p class="form-hint mw-hint">Applied in this order.</p>
          <div v-if="middlewareNames.length" class="mw-selected">
            <div v-for="(name, i) in middlewareNames" :key="name + i" class="mw-row">
              <span class="sf-list-index">{{ i + 1 }}</span>
              <span class="mw-name">{{ name }}</span>
              <span v-if="middlewareType(name)" class="badge badge-info mw-type">{{ middlewareType(name) }}</span>
              <span v-else-if="middlewaresLoaded" class="badge badge-danger mw-type">not defined</span>
              <div class="sf-list-actions">
                <button type="button" class="btn btn-ghost btn-icon btn-sm" title="Move up" :disabled="i === 0" @click="moveMiddleware(i, -1)">
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 15l-6-6-6 6" /></svg>
                </button>
                <button type="button" class="btn btn-ghost btn-icon btn-sm" title="Move down" :disabled="i === middlewareNames.length - 1" @click="moveMiddleware(i, 1)">
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 9l6 6 6-6" /></svg>
                </button>
                <button type="button" class="btn btn-ghost btn-icon btn-sm" title="Remove" @click="removeMiddleware(i)">
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 6L6 18M6 6l12 12" /></svg>
                </button>
              </div>
            </div>
          </div>
          <select v-if="addableMiddlewares.length" class="form-select mw-add" :value="''" @change="addMiddleware($event)">
            <option value="">+ Add middleware…</option>
            <option v-for="mw in addableMiddlewares" :key="mw.id" :value="mw.name">{{ mw.name }} ({{ mw.type }})</option>
          </select>
          <p v-else-if="middlewaresLoaded && !availableMiddlewares.length" class="form-hint">No middlewares in this instance yet.</p>
          <Issues :list="at('middlewares', true)" />
        </FormSection>

        <!-- Health check -->
        <FormSection title="Health check" :summary="healthSummary" :issue-count="count('healthCheck')">
          <SpecFields
            :fields="healthCheckFields"
            :model-value="section('healthCheck')"
            path="healthCheck"
            :issues="activeIssues"
            @update:model-value="v => setTop('healthCheck', v)"
          />
        </FormSection>

        <!-- Maintenance -->
        <FormSection title="Maintenance" :summary="maintenanceOn ? 'ON: requests are not forwarded' : 'off'" :issue-count="count('maintenance')">
          <SpecFields
            :fields="maintenanceFields"
            :model-value="section('maintenance')"
            path="maintenance"
            :issues="activeIssues"
            @update:model-value="v => setTop('maintenance', v)"
          />
          <div v-if="maintenanceHtml" class="html-preview">
            <button type="button" class="btn btn-secondary btn-sm" @click="showHtmlPreview = !showHtmlPreview">
              {{ showHtmlPreview ? 'Hide preview' : 'Preview HTML page' }}
            </button>
            <iframe v-if="showHtmlPreview" class="html-preview-frame" sandbox="" :srcdoc="maintenanceHtml" title="Maintenance page preview"></iframe>
          </div>
        </FormSection>

        <!-- TLS -->
        <FormSection title="TLS certificate" :summary="tlsSummary" :issue-count="count('tls')">
          <SpecFields
            :fields="tlsFields"
            :model-value="section('tls')"
            path="tls"
            :issues="activeIssues"
            @update:model-value="v => setTop('tls', v)"
          />
        </FormSection>

        <!-- Upstream TLS / mTLS -->
        <FormSection title="Upstream TLS / mTLS" :summary="mtlsSummary" :issue-count="count('security.tls')">
          <SpecFields
            :fields="upstreamTlsFields"
            :model-value="upstreamTls"
            path="security.tls"
            :issues="activeIssues"
            @update:model-value="setUpstreamTls"
          />
        </FormSection>

        <!-- Security -->
        <FormSection title="Security" :summary="securitySummary" :issue-count="count('security') - count('security.tls')">
          <SpecFields
            :fields="securityFields"
            :model-value="section('security')"
            path="security"
            :issues="activeIssues"
            @update:model-value="v => setTop('security', v)"
          />
        </FormSection>

        <!-- Metrics -->
        <FormSection title="Metrics" :summary="config.disableMetrics ? 'disabled' : 'collected'" :issue-count="count('disableMetrics')">
          <div class="sf-toggle-row">
            <button type="button" :class="['toggle-btn', { active: !config.disableMetrics }]" @click="setTop('disableMetrics', config.disableMetrics ? undefined : true)">
              <span class="toggle-slider"></span>
            </button>
            <span class="sf-label">Collect Prometheus metrics for this route <code class="sf-key">disableMetrics: {{ !!config.disableMetrics }}</code></span>
          </div>
          <Issues :list="at('disableMetrics')" />
        </FormSection>
      </template>

      <!-- ── YAML ── -->
      <template v-else>
        <div class="form-group">
          <label class="form-label">Route configuration (YAML, without <code>name</code>)</label>
          <CodeEditor v-model="yamlText" language="yaml" min-height="420px" />
          <div v-if="yamlError" class="form-error">{{ yamlError }}</div>
        </div>
      </template>

      <div v-if="submitError" class="form-error submit-error">{{ submitError }}</div>

      <div class="modal-footer">
        <span :class="['cf-status', statusClass]">{{ statusText }}</span>
        <button type="button" class="btn btn-secondary" @click="emit('close')">Cancel</button>
        <button type="button" class="btn btn-primary" :disabled="!canSave" @click="handleSubmit">
          {{ saving ? 'Saving...' : route ? 'Update' : 'Create' }}
        </button>
      </div>
    </div>
  </Modal>
</template>

<script setup lang="ts">
import { ref, computed, watch, defineComponent, h, type PropType } from 'vue'
import { routesApi, type Route, type RouteConfig, type RouteCreateRequest, type ValidationIssue } from '@/api/routes'
import { middlewaresApi, type Middleware } from '@/api/middlewares'
import Modal from '@/components/Modal.vue'
import CodeEditor from '@/components/CodeEditor.vue'
import SpecFields from '@/components/forms/SpecFields.vue'
import TagInput from '@/components/forms/TagInput.vue'
import BackendsEditor from '@/components/forms/BackendsEditor.vue'
import FormSection from '@/components/forms/FormSection.vue'
import IssueList from '@/components/forms/IssueList.vue'
import { useLiveValidation } from '@/components/forms/useLiveValidation'
import { apiErrorMessage, parseServerIssues } from '@/components/forms/apiError'
import { type Obj, clone, getField, isObj, issuesAt, issuesUnder, setField, unknownKeys } from '@/components/forms/fieldSpec'
import { HTTP_METHODS } from '@/components/forms/middlewareSpecs'
import {
  healthCheckFields,
  maintenanceFields,
  routeSchemaFields,
  securityFields,
  tlsFields,
  upstreamTlsFields,
} from '@/components/forms/routeSpecs'
import { parseYaml, toYaml } from '@/utils/yaml'

const props = defineProps<{
  show: boolean
  /** Route being edited, or null to create a new one. */
  route: Route | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'saved', route: Route): void
}>()

/** Inline issue lines under a field. */
const Issues = defineComponent({
  props: { list: { type: Array as PropType<ValidationIssue[]>, required: true } },
  setup(p) {
    return () =>
      p.list.length
        ? h('div', p.list.map(i => h('p', { class: ['sf-issue', i.severity] }, i.message)))
        : null
  },
})

/* ── State ── */
const tab = ref<'form' | 'yaml'>('form')
const formName = ref('')
const config = ref<RouteConfig>({})
const yamlText = ref('')
const yamlError = ref('')
const submitError = ref('')
const serverIssues = ref<ValidationIssue[]>([])
const saving = ref(false)
const upstreamMode = ref<'target' | 'backends'>('target')
const stashedBackends = ref<unknown>(undefined)
const showHtmlPreview = ref(false)
const availableMiddlewares = ref<Middleware[]>([])
const middlewaresLoaded = ref(false)

const newRouteConfig: RouteConfig = { path: '/', enabled: true }

function initForm() {
  yamlError.value = ''
  submitError.value = ''
  serverIssues.value = []
  showHtmlPreview.value = false
  stashedBackends.value = undefined
  tab.value = 'form'
  if (props.route) {
    formName.value = props.route.name
    config.value = clone(props.route.config || {})
  } else {
    formName.value = ''
    config.value = clone(newRouteConfig)
  }
  upstreamMode.value = Array.isArray(config.value.backends) && config.value.backends.length ? 'backends' : 'target'
  fetchAvailableMiddlewares()
}

/* ── Live validation ── */
const validation = useLiveValidation(
  () =>
    props.show && !yamlError.value
      ? { id: props.route?.id, name: formName.value.trim(), config: config.value }
      : null,
  (payload, signal) => routesApi.validate(payload, signal)
)
const { gatewayVersion } = validation

watch(
  () => props.show,
  open => {
    if (open) initForm()
    else validation.reset()
  },
  { immediate: true }
)

// Server-side save errors stand until the config changes.
watch(config, () => { serverIssues.value = [] }, { deep: true })

const activeIssues = computed<ValidationIssue[]>(() =>
  serverIssues.value.length ? serverIssues.value : validation.issues.value
)
const allIssues = activeIssues

const nameIssues = computed(() => {
  const n = formName.value.trim()
  const out: string[] = []
  if (!n) out.push('Name is required.')
  else if (n.length < 2) out.push('Name must be at least 2 characters.')
  return [...out, ...issuesAt(activeIssues.value, 'name').map(i => i.message)]
})

function at(path: string, items = false) {
  return issuesAt(activeIssues.value, path, items)
}
function hasErr(path: string) {
  return issuesAt(activeIssues.value, path, true).some(i => i.severity === 'error')
}
function count(path: string) {
  return issuesUnder(activeIssues.value, path).length
}

const canSave = computed(
  () =>
    !saving.value &&
    !yamlError.value &&
    !nameIssues.value.length &&
    !activeIssues.value.length
)

const statusText = computed(() => {
  if (yamlError.value) return 'YAML does not parse'
  if (validation.validating.value) return 'Checking…'
  if (validation.unavailable.value) return 'Live validation unavailable; the server checks on save'
  if (activeIssues.value.length) return `${activeIssues.value.length} issue${activeIssues.value.length !== 1 ? 's' : ''}`
  if (validation.checked.value) return `Valid for Goma ${gatewayVersion.value || '1.x'}`
  return ''
})
const statusClass = computed(() => {
  if (yamlError.value || activeIssues.value.length) return 'bad'
  if (validation.checked.value && !validation.validating.value) return 'ok'
  return ''
})

/* ── Config read / write helpers ── */
function ev(e: Event): string {
  return (e.target as HTMLInputElement).value
}
function evChecked(e: Event): boolean {
  return (e.target as HTMLInputElement).checked
}
function text(key: string): string {
  const v = getField(config.value, key)
  return v === undefined || v === null ? '' : String(v)
}
function list(key: string): unknown[] {
  const v = getField(config.value, key)
  return Array.isArray(v) ? v : []
}
function section(key: string): Obj | undefined {
  const v = getField(config.value, key)
  return isObj(v) ? v : undefined
}
function setTop(key: string, value: unknown) {
  config.value = setField(config.value, key, value) as RouteConfig
}
function setNumber(key: string, t: string) {
  if (t.trim() === '') return setTop(key, undefined)
  const n = Number(t)
  setTop(key, Number.isFinite(n) ? n : t)
}

/* ── Matching ── */
const methods = computed(() => list('methods').map(String))
function toggleMethod(m: string, checked: boolean) {
  const cur = methods.value
  const next = checked ? [...cur, m] : cur.filter(x => x !== m)
  setTop('methods', HTTP_METHODS.filter(x => next.includes(x)).concat(next.filter(x => !HTTP_METHODS.includes(x))))
}

/* ── Upstream ── */
function setUpstreamMode(mode: 'target' | 'backends') {
  if (mode === upstreamMode.value) return
  if (mode === 'backends') {
    const existing = list('backends')
    if (!existing.length) {
      const restored = Array.isArray(stashedBackends.value) && stashedBackends.value.length ? stashedBackends.value : null
      setTop('backends', restored || [{ endpoint: text('target') }])
      if (!restored) setTop('target', undefined)
    }
  } else {
    const backends = list('backends')
    if (backends.length) {
      stashedBackends.value = clone(backends)
      if (!text('target')) {
        const first = backends.find(isObj)
        setTop('target', first ? getField(first, 'endpoint') : undefined)
      }
      setTop('backends', undefined)
    }
  }
  upstreamMode.value = mode
}

/* ── Middlewares ── */
const middlewareNames = computed(() => list('middlewares').map(String))
const addableMiddlewares = computed(() =>
  availableMiddlewares.value.filter(m => !middlewareNames.value.includes(m.name))
)
function middlewareType(name: string) {
  return availableMiddlewares.value.find(m => m.name === name)?.type || ''
}
function addMiddleware(e: Event) {
  const select = e.target as HTMLSelectElement
  if (select.value) setTop('middlewares', [...middlewareNames.value, select.value])
  select.value = ''
}
function removeMiddleware(i: number) {
  const next = [...middlewareNames.value]
  next.splice(i, 1)
  setTop('middlewares', next)
}
function moveMiddleware(i: number, delta: number) {
  const next = [...middlewareNames.value]
  const [m] = next.splice(i, 1)
  next.splice(i + delta, 0, m)
  setTop('middlewares', next)
}
async function fetchAvailableMiddlewares() {
  middlewaresLoaded.value = false
  try {
    const res = await middlewaresApi.list(0, 100)
    availableMiddlewares.value = res.data.data || []
    middlewaresLoaded.value = true
  } catch { /* non-critical */ }
}

/* ── Security / upstream TLS ── */
const upstreamTls = computed(() => {
  const t = getField(section('security'), 'tls')
  return isObj(t) ? t : undefined
})
function setUpstreamTls(v: Obj) {
  setTop('security', setField(section('security'), 'tls', v))
}

/* ── Section summaries ── */
const matchingSummary = computed(() => {
  const hosts = list('hosts').map(String)
  const parts = [hosts.length ? hosts.join(', ') : 'any host', methods.value.length ? methods.value.join(' ') : 'all methods']
  if (config.value.priority) parts.push(`priority ${config.value.priority}`)
  return parts.join(' · ')
})
const upstreamSummary = computed(() => {
  const backends = list('backends').filter(isObj)
  if (!backends.length) return text('target') || 'no target'
  const canaries = backends.filter(b => Array.isArray(getField(b, 'match')) && (getField(b, 'match') as unknown[]).length).length
  return `${backends.length} backend${backends.length !== 1 ? 's' : ''}${canaries ? `, ${canaries} canary` : ''}`
})
const healthSummary = computed(() => {
  const hc = section('healthCheck')
  if (!hc || !getField(hc, 'path')) return 'off'
  return `${getField(hc, 'path')} every ${getField(hc, 'interval') || '30s'}`
})
const maintenanceOn = computed(() => getField(section('maintenance'), 'enabled') === true)
const maintenanceHtml = computed(() => {
  const v = getField(section('maintenance'), 'html')
  return typeof v === 'string' ? v : ''
})
const tlsSummary = computed(() => {
  const t = section('tls')
  const provider = getField(t, 'provider')
  const cert = getField(t, 'certificate')
  const parts: string[] = []
  if (isObj(cert) && getField(cert, 'cert')) parts.push('custom certificate')
  parts.push(provider === 'none' ? 'no automatic certificate' : provider ? `provider ${provider}` : 'default provider')
  return parts.join(' · ')
})
const mtlsSummary = computed(() => {
  const t = upstreamTls.value
  if (!t) return 'default'
  const parts: string[] = []
  if (getField(t, 'clientCert') && getField(t, 'clientKey')) parts.push('mTLS client certificate')
  if (getField(t, 'rootCAs')) parts.push('custom root CAs')
  if (getField(t, 'insecureSkipVerify') === true) parts.push('verification skipped')
  return parts.join(' · ') || 'default'
})
const securitySummary = computed(() => {
  const s = section('security')
  const parts = [getField(s, 'forwardHostHeaders') === false ? 'host headers not forwarded' : 'host headers forwarded']
  if (getField(s, 'enableExploitProtection') === true) parts.push('exploit protection')
  return parts.join(' · ')
})

/** Keys the form has no editor for: kept, and listed so they are not a surprise. */
const uncovered = computed(() => unknownKeys(routeSchemaFields, config.value))

/* ── Form ↔ YAML ── */
function switchTab(next: 'form' | 'yaml') {
  if (next === tab.value) return
  if (next === 'yaml') {
    yamlText.value = toYaml(config.value)
    yamlError.value = ''
  } else if (yamlError.value) {
    return
  }
  tab.value = next
}

watch(yamlText, txt => {
  if (tab.value !== 'yaml') return
  try {
    const parsed = parseYaml(txt)
    // A pasted full route may carry its name; it lives outside config.
    if (typeof parsed.name === 'string') {
      formName.value = parsed.name
      delete parsed.name
    }
    config.value = parsed as RouteConfig
    yamlError.value = ''
    upstreamMode.value = Array.isArray(parsed.backends) && parsed.backends.length ? 'backends' : 'target'
  } catch (e: any) {
    yamlError.value = `YAML error: ${e?.message?.split('\n')[0] || 'invalid YAML'}`
  }
})

/* ── Submit ── */
async function handleSubmit() {
  submitError.value = ''
  if (yamlError.value || nameIssues.value.length) return
  await validation.flush()
  if (activeIssues.value.length) return

  const payload: RouteCreateRequest = { name: formName.value.trim(), config: config.value }
  saving.value = true
  try {
    const res = props.route
      ? await routesApi.update(props.route.id, payload)
      : await routesApi.create(payload)
    emit('saved', res.data)
    emit('close')
  } catch (e) {
    const msg = apiErrorMessage(e, 'Failed to save route.')
    const parsed = parseServerIssues(msg)
    if (parsed.some(i => i.path)) serverIssues.value = parsed
    else submitError.value = msg
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.mode-tabs {
  margin-bottom: 14px;
}
.upstream-tabs {
  margin-bottom: 14px;
}
.submit-error {
  margin-top: 8px;
}
.modal-footer {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 10px;
  padding-top: 20px;
}
.mw-hint {
  margin: 0 0 8px;
}
.mw-selected {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 10px;
}
.mw-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border: 1px solid var(--border-primary);
  border-radius: var(--radius);
  background: var(--bg-secondary);
}
.mw-name {
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  font-size: 13px;
  font-weight: 500;
  color: var(--text-primary);
}
.mw-type {
  font-size: 10px;
}
.mw-add {
  max-width: 360px;
}
.html-preview {
  margin-top: 12px;
}
.html-preview-frame {
  display: block;
  width: 100%;
  height: 280px;
  margin-top: 8px;
  border: 1px solid var(--border-primary);
  border-radius: var(--radius);
  background: #fff;
}
</style>
