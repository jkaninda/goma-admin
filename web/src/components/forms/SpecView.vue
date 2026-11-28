<template>
  <dl class="sv-grid">
    <template v-for="row in rows" :key="row.key">
      <div class="sv-row">
        <dt>
          {{ row.label }}
          <code class="sf-key">{{ row.key }}</code>
        </dt>
        <dd>
          <!-- Nested object -->
          <div v-if="row.spec?.kind === 'object' && row.spec.fields && isObj(row.value)" class="sv-nested">
            <SpecView :fields="row.spec?.fields || []" :model-value="row.value" />
          </div>

          <!-- List of objects -->
          <div v-else-if="row.spec?.kind === 'objectList' && row.spec.fields && Array.isArray(row.value)" class="sv-items">
            <div v-for="(item, i) in row.value" :key="i" class="sv-item">
              <span class="sf-list-index">{{ i + 1 }}</span>
              <div class="sv-item-body">
                <SpecView v-if="isObj(item)" :fields="row.spec?.fields || []" :model-value="item" />
                <span v-else class="sv-mono">{{ maskLegacy(item) }}</span>
              </div>
            </div>
          </div>

          <!-- Map -->
          <div v-else-if="row.spec?.kind === 'map' && isObj(row.value)" class="sv-map">
            <div v-for="(v, k) in row.value" :key="k" class="sv-map-row">
              <span class="sv-mono sv-map-key">{{ k }}</span>
              <span class="sv-arrow">→</span>
              <span class="sv-mono">{{ v === '' ? '(removed)' : display(v) }}</span>
            </div>
          </div>

          <!-- Boolean -->
          <span v-else-if="typeof row.value === 'boolean'" :class="['badge', row.value ? 'badge-success' : 'badge-neutral']">
            {{ row.value ? 'Yes' : 'No' }}
          </span>

          <!-- Scalar list -->
          <div v-else-if="Array.isArray(row.value) && row.value.every(isScalar)" class="sv-tags">
            <span v-for="(v, i) in row.value" :key="i" class="sv-tag">{{ v }}</span>
          </div>

          <!-- Secret -->
          <span v-else-if="row.spec?.secret" class="sv-mono sv-secret">••••••••</span>

          <!-- Multi-line -->
          <pre v-else-if="typeof row.value === 'string' && row.value.includes('\n')" class="sv-pre">{{ row.value }}</pre>

          <!-- Scalar / other -->
          <span v-else :class="{ 'sv-mono': typeof row.value !== 'string' || row.spec?.mono || !row.spec }">{{ display(row.value) }}</span>

          <span v-if="row.unknown" class="badge badge-warning sv-unknown" title="Not a key of this middleware type; the gateway ignores it">unknown key</span>
        </dd>
      </div>
    </template>
  </dl>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { type FieldSpec, type Obj, isObj } from './fieldSpec'
import './forms.css'

const props = withDefaults(
  defineProps<{
    fields: FieldSpec[]
    modelValue: Obj | undefined
    /** Flag keys the spec does not know (off for plugin types, which have no spec). */
    markUnknown?: boolean
  }>(),
  { markUnknown: true }
)

interface Row {
  key: string
  label: string
  value: unknown
  spec?: FieldSpec
  unknown: boolean
}

/** Spec fields that are set, in spec order, followed by keys the spec does not know. */
const rows = computed<Row[]>(() => {
  const obj = props.modelValue || {}
  const out: Row[] = []
  const seen = new Set<string>()
  for (const f of props.fields) {
    const key = Object.keys(obj).find(k => k.toLowerCase() === f.key.toLowerCase())
    if (key === undefined) continue
    seen.add(key)
    const value = obj[key]
    if (value === undefined || value === null) continue
    out.push({ key, label: f.label, value, spec: f, unknown: false })
  }
  for (const [key, value] of Object.entries(obj)) {
    if (seen.has(key) || value === undefined || value === null) continue
    out.push({ key, label: key, value, unknown: props.markUnknown })
  }
  return out
})

function isScalar(v: unknown): boolean {
  return ['string', 'number', 'boolean'].includes(typeof v)
}

function display(v: unknown): string {
  if (typeof v === 'string') return v
  return JSON.stringify(v)
}

/** Legacy "user:pass" entries: show the user, never the password. */
function maskLegacy(v: unknown): string {
  const s = String(v ?? '')
  const i = s.indexOf(':')
  return i >= 0 ? `${s.slice(0, i)}:••••••••` : s
}
</script>

<style scoped>
.sv-grid {
  display: flex;
  flex-direction: column;
  margin: 0;
}
.sv-row {
  display: grid;
  grid-template-columns: minmax(140px, 220px) minmax(0, 1fr);
  gap: 12px;
  padding: 8px 0;
  border-bottom: 1px solid var(--border-secondary);
}
.sv-row:last-child {
  border-bottom: none;
}
.sv-row dt {
  font-size: 13px;
  color: var(--text-tertiary);
  font-weight: 500;
}
.sv-row dt .sf-key {
  display: block;
  margin: 2px 0 0;
}
.sv-row dd {
  margin: 0;
  font-size: 13px;
  color: var(--text-primary);
  min-width: 0;
  overflow-wrap: anywhere;
}
.sv-mono {
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  font-size: 12.5px;
}
.sv-secret {
  color: var(--text-muted);
}
.sv-pre {
  margin: 0;
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  font-size: 12px;
  white-space: pre-wrap;
  background: var(--bg-secondary);
  border: 1px solid var(--border-primary);
  border-radius: var(--radius-sm);
  padding: 8px 10px;
  max-height: 200px;
  overflow: auto;
}
.sv-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.sv-tag {
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  font-size: 12px;
  padding: 2px 8px;
  border-radius: var(--radius-sm);
  background: var(--bg-tertiary);
  color: var(--text-secondary);
}
.sv-nested {
  border-left: 2px solid var(--border-primary);
  padding-left: 12px;
}
.sv-items {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.sv-item {
  display: flex;
  gap: 10px;
  align-items: flex-start;
}
.sv-item-body {
  flex: 1;
  min-width: 0;
  border-left: 2px solid var(--border-primary);
  padding-left: 10px;
}
.sv-map {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.sv-map-row {
  display: flex;
  gap: 8px;
  align-items: baseline;
  flex-wrap: wrap;
}
.sv-map-key {
  color: var(--primary-600);
}
.sv-arrow {
  color: var(--text-muted);
}
.sv-unknown {
  margin-left: 8px;
  font-size: 10px;
}
</style>
