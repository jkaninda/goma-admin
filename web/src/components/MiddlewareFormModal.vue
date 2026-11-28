<template>
  <Modal
    :show="show"
    :title="middleware ? 'Edit Middleware' : 'New Middleware'"
    size="xl"
    @close="emit('close')"
  >
    <div class="modal-body">
      <div class="form-grid">
        <div class="form-group">
          <label class="form-label">Name<span class="sf-req">*</span></label>
          <input v-model="form.name" :class="['form-input', { 'sf-invalid': nameError }]" placeholder="rate-limit" />
          <p v-if="nameError" class="sf-issue error">{{ nameError }}</p>
        </div>
        <div class="form-group">
          <label class="form-label">Type<span class="sf-req">*</span></label>
          <select :class="['form-select', { 'sf-invalid': typeErrors.length }]" :value="typeSelectValue" @change="onTypeSelect">
            <option value="" disabled>Select a type…</option>
            <optgroup v-for="g in typeGroups" :key="g.category" :label="g.label">
              <option v-for="t in g.types" :key="t.type" :value="t.type">{{ t.name }} ({{ t.type }})</option>
            </optgroup>
            <optgroup v-if="extraTypeOption" label="Current">
              <option :value="extraTypeOption.value">{{ extraTypeOption.label }}</option>
            </optgroup>
            <option :value="PLUGIN">Plugin / custom type…</option>
          </select>
          <input
            v-if="pluginMode"
            v-model="form.type"
            class="form-input plugin-type-input"
            placeholder="myPlugin"
          />
          <p v-if="currentTypeInfo" class="form-hint">
            <span :class="['badge', categoryBadge(currentTypeInfo.category)]">{{ categoryLabel(currentTypeInfo.category) }}</span>
            {{ currentTypeInfo.description }}
          </p>
          <p v-for="(iss, i) in typeIssues" :key="i" :class="['sf-issue', iss.severity]">{{ iss.message }}</p>
        </div>
      </div>

      <div class="tabs mode-tabs">
        <button :class="['tab', { active: tab === 'form' }]" :disabled="!formAvailable" :title="formAvailable ? '' : formUnavailableReason" @click="switchTab('form')">Form</button>
        <button :class="['tab', { active: tab === 'yaml' }]" @click="switchTab('yaml')">YAML</button>
      </div>

      <IssueList :issues="displayIssues" :gateway-version="validation.gatewayVersion.value" prefix="config." />

      <!-- ── Form ── -->
      <template v-if="tab === 'form'">
        <FormSection title="Paths" :summary="pathsList.length ? pathsList.join(', ') : pathsEmptySummary" :issue-count="count('paths')" default-open>
          <TagInput
            :model-value="pathsList"
            placeholder="/api/.*  (Enter to add)"
            :invalid="issuesAt(activeIssues, 'paths', true).length > 0"
            @update:model-value="v => setConfig('paths', v)"
          />
          <p class="form-hint">{{ pathsHint }}</p>
          <p v-for="(iss, i) in issuesAt(activeIssues, 'paths', true)" :key="i" :class="['sf-issue', iss.severity]">{{ iss.message }}</p>
        </FormSection>

        <FormSection :title="`Rule${currentTypeInfo ? ': ' + currentTypeInfo.name : ''}`" :issue-count="count('rule')" default-open>
          <div v-if="uncovered.length" class="cf-note">
            Not part of the {{ form.type }} rule, kept as-is:
            <code v-for="k in uncovered" :key="k">{{ k }} </code>
            <button type="button" class="btn btn-ghost btn-sm" @click="dropUncovered">Remove them</button>
          </div>
          <p v-for="(iss, i) in issuesAt(activeIssues, 'rule')" :key="i" :class="['sf-issue', iss.severity, 'rule-own-issue']">{{ iss.message }}</p>
          <SpecFields
            v-if="ruleSpec"
            :fields="ruleSpec"
            :model-value="ruleObj"
            path="rule"
            :issues="activeIssues"
            @update:model-value="v => setConfig('rule', v)"
          />
        </FormSection>
      </template>

      <!-- ── YAML ── -->
      <template v-else>
        <div v-if="!formAvailable" class="cf-note">{{ formUnavailableReason }}</div>
        <div class="form-group">
          <label class="form-label">Config (YAML): <code>paths</code> and <code>rule</code></label>
          <CodeEditor v-model="yamlText" language="yaml" min-height="340px" />
          <div v-if="yamlError" class="form-error">{{ yamlError }}</div>
        </div>
      </template>

      <div v-if="submitError" class="form-error submit-error">{{ submitError }}</div>

      <div class="modal-footer">
        <span :class="['cf-status', statusClass]">{{ statusText }}</span>
        <button type="button" class="btn btn-secondary" @click="emit('close')">Cancel</button>
        <button type="button" class="btn btn-primary" :disabled="!canSave" @click="handleSubmit">
          {{ saving ? 'Saving...' : middleware ? 'Update' : 'Create' }}
        </button>
      </div>
    </div>
  </Modal>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch } from 'vue'
import {
  middlewaresApi,
  type Middleware,
  type MiddlewareConfig,
  type MiddlewareCreateRequest,
  type MiddlewareTypeInfo,
  type ValidationIssue,
} from '@/api/middlewares'
import Modal from '@/components/Modal.vue'
import CodeEditor from '@/components/CodeEditor.vue'
import SpecFields from '@/components/forms/SpecFields.vue'
import TagInput from '@/components/forms/TagInput.vue'
import FormSection from '@/components/forms/FormSection.vue'
import IssueList from '@/components/forms/IssueList.vue'
import { useLiveValidation } from '@/components/forms/useLiveValidation'
import { apiErrorMessage, apiErrorStatus, parseServerIssues } from '@/components/forms/apiError'
import { type Obj, clone, getField, isObj, issuesAt, issuesUnder, setField, unknownKeys } from '@/components/forms/fieldSpec'
import {
  canonicalType,
  middlewareRuleSpecs,
  pathsBehaviour,
  ruleSpecFor,
  ruleTemplates,
} from '@/components/forms/middlewareSpecs'
import { parseYaml, toYaml } from '@/utils/yaml'

const props = defineProps<{
  show: boolean
  /** Middleware being edited, or null to create a new one. */
  middleware: Middleware | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'saved', middleware: Middleware): void
}>()

const PLUGIN = '__plugin__'

const CATEGORY_LABELS: Record<string, string> = {
  auth: 'Authentication',
  security: 'Security',
  traffic: 'Traffic',
  transform: 'Transform',
  performance: 'Performance',
  observability: 'Observability',
}
const CATEGORY_BADGES: Record<string, string> = {
  auth: 'badge-danger',
  security: 'badge-danger',
  traffic: 'badge-warning',
  transform: 'badge-info',
  performance: 'badge-success',
  observability: 'badge-neutral',
}
const REMOVED_TYPES: Record<string, string> = { oauth: 'oidc', oauth2: 'oidc' }

/* ── State ── */
const form = reactive({ name: '', type: '' })
const config = ref<MiddlewareConfig>({})
const tab = ref<'form' | 'yaml'>('form')
const yamlText = ref('')
const yamlError = ref('')
const submitError = ref('')
const serverIssues = ref<ValidationIssue[]>([])
const saving = ref(false)
const pluginMode = ref(false)
const typesCatalog = ref<MiddlewareTypeInfo[]>([])

/* ── Types catalog ── */
async function loadTypes() {
  if (typesCatalog.value.length) return
  try {
    const res = await middlewaresApi.types()
    typesCatalog.value = Array.isArray(res.data) ? res.data : []
  } catch {
    // Fall back to the built-in list so the picker still works.
    typesCatalog.value = Object.keys(middlewareRuleSpecs).map(t => ({ type: t, name: t, description: '', category: 'other' }))
  }
}

const typeGroups = computed(() => {
  const groups = new Map<string, MiddlewareTypeInfo[]>()
  for (const t of typesCatalog.value) {
    if (t.aliasOf) continue // aliases are recognised, not offered
    const list = groups.get(t.category) || []
    list.push(t)
    groups.set(t.category, list)
  }
  const order = Object.keys(CATEGORY_LABELS)
  return [...groups.entries()]
    .sort(([a], [b]) => (order.indexOf(a) + 1 || 99) - (order.indexOf(b) + 1 || 99))
    .map(([category, types]) => ({ category, label: categoryLabel(category), types }))
})

const currentTypeInfo = computed(() => {
  const t = form.type
  const info = typesCatalog.value.find(i => i.type === t)
  if (info?.aliasOf) {
    const canon = typesCatalog.value.find(i => i.type === info.aliasOf)
    return { ...(canon || info), description: `Alias of ${info.aliasOf}. ${canon?.description || ''}`.trim() }
  }
  return info || null
})

const isListed = computed(() => typeGroups.value.some(g => g.types.some(t => t.type === form.type)))

/** The current type when it is not offered in the picker: an alias, a removed type, or a plugin. */
const extraTypeOption = computed(() => {
  const t = form.type
  if (!t || isListed.value || pluginMode.value) return null
  const info = typesCatalog.value.find(i => i.type === t)
  if (info?.aliasOf) return { value: t, label: `${t} (alias of ${info.aliasOf})` }
  if (REMOVED_TYPES[t]) return { value: t, label: `${t} (removed in 1.x, use ${REMOVED_TYPES[t]})` }
  return null
})

const typeSelectValue = computed(() => {
  if (pluginMode.value) return PLUGIN
  if (!form.type) return ''
  if (isListed.value || extraTypeOption.value) return form.type
  return PLUGIN
})

function categoryLabel(c: string) {
  return CATEGORY_LABELS[c] || c
}
function categoryBadge(c: string) {
  return CATEGORY_BADGES[c] || 'badge-info'
}

function onTypeSelect(e: Event) {
  const value = (e.target as HTMLSelectElement).value
  if (value === PLUGIN) {
    pluginMode.value = true
    if (isListed.value || extraTypeOption.value) form.type = ''
    return
  }
  pluginMode.value = false
  const before = form.type
  form.type = value
  // A new middleware starts from a template for its type.
  if (!props.middleware && canonicalType(before) !== canonicalType(value)) {
    const rule = config.value.rule
    const untouched = rule === undefined || (isObj(rule) && (!Object.keys(rule).length || JSON.stringify(rule) === JSON.stringify(ruleTemplates[canonicalType(before)])))
    if (untouched) setConfig('rule', clone(ruleTemplates[canonicalType(value)]))
    // Creating: leave the "pick a type" YAML fallback once a form exists for the type.
    if (tab.value === 'yaml' && formAvailable.value && !yamlError.value) tab.value = 'form'
  }
}

/* ── Init ── */
function initForm() {
  yamlError.value = ''
  submitError.value = ''
  serverIssues.value = []
  if (props.middleware) {
    form.name = props.middleware.name
    form.type = props.middleware.type
    config.value = clone(props.middleware.config || {})
  } else {
    form.name = ''
    form.type = ''
    config.value = {}
  }
  pluginMode.value = false
  loadTypes().then(() => {
    // Unknown, non-removed types are plugins.
    if (form.type && !typesCatalog.value.some(t => t.type === form.type) && !REMOVED_TYPES[form.type]) {
      pluginMode.value = true
    }
  })
  tab.value = formAvailable.value ? 'form' : 'yaml'
  if (tab.value === 'yaml') yamlText.value = toYaml(config.value)
}

/* ── Rule ── */
const ruleSpec = computed(() => ruleSpecFor(form.type))
const ruleIsEncrypted = computed(() => typeof config.value.rule === 'string')
const ruleObj = computed<Obj | undefined>(() => (isObj(config.value.rule) ? config.value.rule : undefined))
const formAvailable = computed(() => !!ruleSpec.value && !ruleIsEncrypted.value && (config.value.rule === undefined || isObj(config.value.rule)))
const formUnavailableReason = computed(() => {
  if (ruleIsEncrypted.value) return 'This rule is encrypted; only the gateway can read it. Edit it as YAML.'
  if (!form.type) return 'Pick a type to get a form for its rule.'
  if (!ruleSpec.value) return `"${form.type}" is not a built-in type, so its rule is edited as YAML.`
  return 'The rule is not a map; fix it in YAML.'
})

// Leave the form when it can no longer represent the config (type → plugin, rule → string).
watch(formAvailable, ok => {
  if (!ok && tab.value === 'form') {
    yamlText.value = toYaml(config.value)
    tab.value = 'yaml'
  }
})

const uncovered = computed(() => (ruleSpec.value ? unknownKeys(ruleSpec.value, ruleObj.value, 'rule') : []))

function dropUncovered() {
  let rule: Obj = { ...(ruleObj.value || {}) }
  for (const path of uncovered.value) {
    // Only top-level and simple nested paths (rule.a.b); list items stay.
    const parts = path.replace(/^rule\./, '').split('.')
    if (parts.some(p => p.includes('['))) continue
    rule = dropPath(rule, parts)
  }
  setConfig('rule', rule)
}
function dropPath(obj: Obj, parts: string[]): Obj {
  const [head, ...rest] = parts
  const next = { ...obj }
  if (!rest.length) delete next[head]
  else if (isObj(next[head])) next[head] = dropPath(next[head] as Obj, rest)
  return next
}

/* ── Paths ── */
const pathsList = computed(() => {
  const p = getField(config.value, 'paths')
  return Array.isArray(p) ? p.map(String) : []
})
const pathsHint = computed(() => {
  const base = 'Case-insensitive regular expressions anchored to the start of the path (wildcards like /api/* also work), relative to the route path.'
  switch (pathsBehaviour(form.type)) {
    case 'required': return `${base} httpCache caches nothing until paths are set.`
    case 'ignored': return `${form.type} ignores paths and applies to the whole route.`
    default: return `${base} Empty applies to the whole route.`
  }
})
const pathsEmptySummary = computed(() => (pathsBehaviour(form.type) === 'required' ? 'none: nothing is cached' : 'whole route'))

function setConfig(key: string, value: unknown) {
  config.value = setField(config.value, key, value) as MiddlewareConfig
}

/* ── Validation ── */
const validation = useLiveValidation(
  () =>
    props.show && !yamlError.value && form.type.trim()
      ? { name: form.name.trim(), type: form.type.trim(), config: config.value }
      : null,
  (payload, signal) => middlewaresApi.validate(payload, signal)
)

watch(
  () => props.show,
  open => {
    if (open) initForm()
    else validation.reset()
  },
  { immediate: true }
)

watch([config, () => form.type], () => { serverIssues.value = [] }, { deep: true })

const activeIssues = computed<ValidationIssue[]>(() => {
  if (!form.type.trim()) return []
  return serverIssues.value.length ? serverIssues.value : validation.issues.value
})

/** The "not a built-in type" warning is expected for plugins and does not block saving. */
function isPluginNotice(i: ValidationIssue) {
  return i.path === 'type' && i.severity === 'warning'
}
const blockingIssues = computed(() => activeIssues.value.filter(i => !isPluginNotice(i)))
const displayIssues = computed(() => blockingIssues.value)
const typeIssues = computed(() => issuesAt(activeIssues.value, 'type'))
const typeErrors = computed(() => [
  ...(form.type.trim() ? [] : ['Type is required.']),
  ...typeIssues.value.filter(i => i.severity === 'error').map(i => i.message),
])

const nameError = computed(() => {
  const n = form.name.trim()
  if (!n) return 'Name is required.'
  if (n.length < 2) return 'Name must be at least 2 characters.'
  return ''
})

function count(path: string) {
  return issuesUnder(blockingIssues.value, path).length
}

const canSave = computed(
  () => !saving.value && !yamlError.value && !nameError.value && !!form.type.trim() && !blockingIssues.value.length
)

const statusText = computed(() => {
  if (yamlError.value) return 'YAML does not parse'
  if (!form.type.trim()) return 'Pick a type'
  if (validation.validating.value) return 'Checking…'
  if (validation.unavailable.value) return 'Live validation unavailable; the server checks on save'
  if (blockingIssues.value.length) return `${blockingIssues.value.length} issue${blockingIssues.value.length !== 1 ? 's' : ''}`
  if (validation.checked.value) return `Valid for Goma ${validation.gatewayVersion.value || '1.x'}`
  return ''
})
const statusClass = computed(() => {
  if (yamlError.value || blockingIssues.value.length) return 'bad'
  if (validation.checked.value && !validation.validating.value) return 'ok'
  return ''
})

/* ── Form ↔ YAML ── */
function switchTab(next: 'form' | 'yaml') {
  if (next === tab.value) return
  if (next === 'yaml') {
    yamlText.value = toYaml(config.value)
    yamlError.value = ''
  } else if (yamlError.value || !formAvailable.value) {
    return
  }
  tab.value = next
}

watch(yamlText, txt => {
  if (tab.value !== 'yaml') return
  try {
    const parsed = txt.trim() ? parseYaml(txt) : {}
    // A pasted full middleware may carry name and type; they live outside config.
    if (typeof parsed.name === 'string') {
      form.name = parsed.name
      delete parsed.name
    }
    if (typeof parsed.type === 'string') {
      form.type = parsed.type
      pluginMode.value = !typesCatalog.value.some(t => t.type === parsed.type) && !REMOVED_TYPES[parsed.type]
      delete parsed.type
    }
    config.value = parsed as MiddlewareConfig
    yamlError.value = ''
  } catch (e: any) {
    yamlError.value = `YAML error: ${e?.message?.split('\n')[0] || 'invalid YAML'}`
  }
})

/* ── Submit ── */
async function handleSubmit() {
  submitError.value = ''
  if (yamlError.value || nameError.value || !form.type.trim()) return
  await validation.flush()
  if (blockingIssues.value.length) return

  const data: MiddlewareCreateRequest = { name: form.name.trim(), type: form.type.trim(), config: config.value }
  saving.value = true
  try {
    const res = props.middleware
      ? await middlewaresApi.update(props.middleware.id, data)
      : await middlewaresApi.create(data)
    emit('saved', res.data)
    emit('close')
  } catch (e) {
    const msg = apiErrorMessage(e, 'Failed to save middleware.')
    // 409: renaming a middleware routes still reference.
    if (apiErrorStatus(e) === 409) {
      submitError.value = msg
      return
    }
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
.mode-tabs .tab:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
.plugin-type-input {
  margin-top: 6px;
}
.form-hint .badge {
  font-size: 10px;
  margin-right: 4px;
}
.rule-own-issue {
  margin: 0 0 10px;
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
</style>
