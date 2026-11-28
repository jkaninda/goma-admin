<template>
  <div class="sf-grid">
    <div
      v-for="f in fields"
      :key="f.key"
      :class="['sf-field', { 'sf-wide': isWide(f) }]"
    >
      <!-- Boolean: label and toggle on one line -->
      <template v-if="f.kind === 'boolean'">
        <div class="sf-toggle-row">
          <button
            type="button"
            :class="['toggle-btn', { active: boolValue(f) }]"
            :aria-pressed="boolValue(f)"
            @click="toggle(f)"
          >
            <span class="toggle-slider"></span>
          </button>
          <span class="sf-label">
            {{ f.label }}
            <code class="sf-key">{{ f.key }}</code>
          </span>
        </div>
        <p v-if="f.help" class="form-hint">{{ f.help }}</p>
      </template>

      <!-- Nested object -->
      <div v-else-if="f.kind === 'object'" class="sf-object">
        <button type="button" class="sf-object-header" @click="toggleOpen(f)">
          <svg :class="['sf-chevron', { open: isOpen(f) }]" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M9 6l6 6-6 6" /></svg>
          <span class="sf-label">{{ f.label }}</span>
          <code class="sf-key">{{ f.key }}</code>
          <span v-if="!isOpen(f) && !isEmptyValue(raw(f))" class="sf-set-badge">configured</span>
          <span v-if="countUnder(f)" class="sf-issue-count">{{ countUnder(f) }}</span>
        </button>
        <div v-if="isOpen(f)" class="sf-object-body">
          <p v-if="f.help" class="form-hint sf-object-help">{{ f.help }}</p>
          <p v-for="(iss, n) in own(f)" :key="n" :class="['sf-issue', iss.severity]">{{ iss.message }}</p>
          <SpecFields
            :fields="f.fields || []"
            :model-value="asObj(raw(f))"
            :path="fp(f)"
            :issues="issues"
            @update:model-value="v => update(f, v)"
          />
        </div>
      </div>

      <!-- List of objects -->
      <div v-else-if="f.kind === 'objectList'" class="sf-list">
        <div class="sf-list-header">
          <span class="sf-label">
            {{ f.label }}<span v-if="f.required" class="sf-req">*</span>
            <code class="sf-key">{{ f.key }}</code>
          </span>
          <button type="button" class="btn btn-secondary btn-sm" @click="addItem(f)">+ Add {{ f.itemNoun || 'item' }}</button>
        </div>
        <p v-if="f.help" class="form-hint">{{ f.help }}</p>
        <p v-for="(iss, n) in own(f)" :key="n" :class="['sf-issue', iss.severity]">{{ iss.message }}</p>
        <div v-for="(item, i) in listValue(f)" :key="i" class="sf-list-item">
          <div class="sf-list-item-header">
            <span class="sf-list-index">{{ i + 1 }}</span>
            <span class="sf-list-title">{{ itemTitle(f, item) }}</span>
            <span v-if="countUnderPath(itemPath(f, i))" class="sf-issue-count">{{ countUnderPath(itemPath(f, i)) }}</span>
            <div class="sf-list-actions">
              <button type="button" class="btn btn-ghost btn-icon btn-sm" title="Move up" :disabled="i === 0" @click="moveItem(f, i, -1)">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 15l-6-6-6 6" /></svg>
              </button>
              <button type="button" class="btn btn-ghost btn-icon btn-sm" title="Move down" :disabled="i === listValue(f).length - 1" @click="moveItem(f, i, 1)">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 9l6 6 6-6" /></svg>
              </button>
              <button type="button" class="btn btn-ghost btn-icon btn-sm" title="Remove" @click="removeItem(f, i)">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 6L6 18M6 6l12 12" /></svg>
              </button>
            </div>
          </div>
          <p v-for="(iss, n) in itemIssues(f, i)" :key="n" :class="['sf-issue', iss.severity]">{{ iss.message }}</p>
          <SpecFields
            v-if="isObj(item)"
            :fields="f.fields || []"
            :model-value="item"
            :path="itemPath(f, i)"
            :issues="issues"
            @update:model-value="v => updateItem(f, i, v)"
          />
          <div v-else class="form-group">
            <input
              class="form-input sf-mono"
              :value="String(item ?? '')"
              @input="updateItem(f, i, ev($event))"
            />
            <p class="form-hint">Legacy string entry, kept as written.</p>
          </div>
        </div>
      </div>

      <!-- Scalar, list and map fields -->
      <template v-else>
        <label class="form-label sf-label-block">
          {{ f.label }}<span v-if="f.required" class="sf-req">*</span>
          <code class="sf-key">{{ f.key }}</code>
        </label>

        <div v-if="f.kind === 'string' || f.kind === 'size'" class="sf-input-wrap">
          <input
            :class="['form-input', { 'sf-mono': f.mono || f.secret, 'sf-invalid': hasError(f), 'sf-has-reveal': f.secret }]"
            :type="f.secret && !revealed[f.key] ? 'password' : 'text'"
            :autocomplete="f.secret ? 'new-password' : 'off'"
            :placeholder="placeholderFor(f)"
            :value="scalarText(f)"
            :list="f.options?.length ? listId(f) : undefined"
            @input="onScalar(f, ev($event))"
          />
          <datalist v-if="f.options?.length" :id="listId(f)">
            <option v-for="o in f.options" :key="o.value" :value="o.value">{{ o.label || o.value }}</option>
          </datalist>
          <button
            v-if="f.secret"
            type="button"
            class="sf-reveal"
            @click="revealed[f.key] = !revealed[f.key]"
          >{{ revealed[f.key] ? 'Hide' : 'Show' }}</button>
        </div>

        <textarea
          v-else-if="f.kind === 'text'"
          :class="['form-textarea', { 'sf-mono': f.mono, 'sf-invalid': hasError(f) }]"
          :rows="f.rows || 3"
          :placeholder="placeholderFor(f)"
          :value="scalarText(f)"
          @input="onScalar(f, ev($event))"
        ></textarea>

        <input
          v-else-if="f.kind === 'number'"
          type="number"
          :class="['form-input', { 'sf-invalid': hasError(f) }]"
          :placeholder="placeholderFor(f)"
          :value="scalarText(f)"
          @input="onNumber(f, ev($event))"
        />

        <select
          v-else-if="f.kind === 'enum'"
          :class="['form-select', { 'sf-invalid': hasError(f) }]"
          :value="scalarText(f)"
          @change="onScalar(f, ev($event))"
        >
          <option value="">{{ f.default !== undefined ? `Default (${f.default})` : f.required ? 'Select…' : 'Not set' }}</option>
          <option v-for="o in enumOptions(f)" :key="o.value" :value="o.value">{{ o.label || o.value }}</option>
        </select>

        <select
          v-else-if="f.kind === 'tristate'"
          :class="['form-select', { 'sf-invalid': hasError(f) }]"
          :value="triValue(f)"
          @change="onTri(f, ev($event))"
        >
          <option value="">Default ({{ f.default === true ? 'on' : f.default === false ? 'off' : f.default }})</option>
          <option value="true">On</option>
          <option value="false">Off</option>
        </select>

        <div v-else-if="f.kind === 'multiEnum'" class="sf-checks">
          <label v-for="o in f.options || []" :key="o.value" class="checkbox-label">
            <input
              type="checkbox"
              :checked="listValue(f).map(String).includes(o.value)"
              @change="onMulti(f, o.value, evChecked($event))"
            />
            {{ o.label || o.value }}
          </label>
        </div>

        <TagInput
          v-else-if="f.kind === 'stringList' || f.kind === 'numberList'"
          :model-value="listValue(f)"
          :numeric="f.kind === 'numberList'"
          :placeholder="f.placeholder"
          :suggestions="f.options"
          :ordered="!!f.options?.length"
          :invalid="hasError(f)"
          @update:model-value="v => update(f, v)"
        />

        <KeyValueEditor
          v-else-if="f.kind === 'map'"
          :model-value="raw(f)"
          :key-placeholder="f.keyPlaceholder"
          :value-placeholder="f.valuePlaceholder"
          @update:model-value="v => update(f, v)"
        />

        <p v-if="f.help" class="form-hint">{{ f.help }}</p>
      </template>

      <template v-if="f.kind !== 'object' && f.kind !== 'objectList'">
        <p v-for="(iss, n) in fieldIssues(f)" :key="n" :class="['sf-issue', iss.severity]">{{ iss.message }}</p>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive } from 'vue'
import TagInput from './TagInput.vue'
import KeyValueEditor from './KeyValueEditor.vue'
import {
  type FieldSpec,
  type Obj,
  type ValidationIssue,
  getField,
  setField,
  isObj,
  isEmptyValue,
  joinPath,
  issuesAt,
  issuesUnder,
} from './fieldSpec'
import './forms.css'

const props = withDefaults(
  defineProps<{
    fields: FieldSpec[]
    modelValue: Obj | undefined
    /** Path of `modelValue` within the validated config, e.g. `rule.session`. */
    path?: string
    issues?: ValidationIssue[]
  }>(),
  { path: '', issues: () => [] }
)

const emit = defineEmits<{ 'update:modelValue': [value: Obj] }>()

const uid = Math.random().toString(36).slice(2, 8)
const revealed = reactive<Record<string, boolean>>({})
const openState = reactive<Record<string, boolean>>({})

/* ── Reading ── */

function raw(f: FieldSpec): unknown {
  return getField(props.modelValue, f.key)
}

function asObj(v: unknown): Obj | undefined {
  return isObj(v) ? v : undefined
}

function listValue(f: FieldSpec): unknown[] {
  const v = raw(f)
  return Array.isArray(v) ? v : []
}

function scalarText(f: FieldSpec): string {
  const v = raw(f)
  if (v === undefined || v === null) return ''
  return typeof v === 'object' ? JSON.stringify(v) : String(v)
}

function boolValue(f: FieldSpec): boolean {
  const v = raw(f)
  if (v === undefined || v === null) return f.default === true
  return v === true
}

function triValue(f: FieldSpec): string {
  const v = raw(f)
  return v === true ? 'true' : v === false ? 'false' : ''
}

function enumOptions(f: FieldSpec) {
  const list = f.options || []
  const cur = scalarText(f)
  // Keep an unrecognised value selectable rather than silently replacing it.
  if (cur && !list.some(o => o.value === cur)) return [...list, { value: cur, label: `${cur} (unrecognised)` }]
  return list
}

function placeholderFor(f: FieldSpec): string {
  if (f.placeholder) return f.placeholder
  if (f.default !== undefined) return String(f.default)
  return ''
}

function isWide(f: FieldSpec): boolean {
  if (f.wide) return true
  return ['text', 'stringList', 'numberList', 'map', 'object', 'objectList', 'multiEnum'].includes(f.kind)
}

function listId(f: FieldSpec): string {
  return `sf-${uid}-${f.key}`
}

function itemTitle(f: FieldSpec, item: unknown): string {
  if (f.itemTitleKey && isObj(item)) {
    const t = getField(item, f.itemTitleKey)
    if (t !== undefined && t !== '') return String(t)
  }
  if (typeof item === 'string') return item.split(':')[0]
  return f.itemNoun || 'item'
}

/* ── Writing ── */

function ev(e: Event): string {
  return (e.target as HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement).value
}

function evChecked(e: Event): boolean {
  return (e.target as HTMLInputElement).checked
}

function update(f: FieldSpec, value: unknown) {
  emit('update:modelValue', setField(props.modelValue, f.key, value))
}

function onScalar(f: FieldSpec, text: string) {
  if (f.kind === 'size' && /^\d+$/.test(text.trim())) {
    update(f, Number(text.trim()))
    return
  }
  update(f, text === '' ? undefined : text)
}

function onNumber(f: FieldSpec, text: string) {
  if (text.trim() === '') return update(f, undefined)
  const n = Number(text)
  update(f, Number.isFinite(n) ? n : text)
}

function toggle(f: FieldSpec) {
  const next = !boolValue(f)
  if (next) update(f, true)
  // Keys defaulting to true need an explicit false; others are simply removed.
  else update(f, f.default === true ? false : undefined)
}

function onTri(f: FieldSpec, v: string) {
  update(f, v === 'true' ? true : v === 'false' ? false : undefined)
}

function onMulti(f: FieldSpec, value: string, checked: boolean) {
  const cur = listValue(f).map(String)
  const next = checked
    ? (f.options || []).map(o => o.value).filter(o => o === value || cur.includes(o))
    : cur.filter(v => v !== value)
  // Preserve values not among the options (e.g. lowercase methods).
  const extra = cur.filter(v => !(f.options || []).some(o => o.value === v))
  update(f, checked ? [...next, ...extra] : next)
}

function addItem(f: FieldSpec) {
  update(f, [...listValue(f), {}])
  openState[f.key] = true
}

function removeItem(f: FieldSpec, i: number) {
  const next = [...listValue(f)]
  next.splice(i, 1)
  update(f, next)
}

function moveItem(f: FieldSpec, i: number, delta: number) {
  const next = [...listValue(f)]
  const [it] = next.splice(i, 1)
  next.splice(i + delta, 0, it)
  update(f, next)
}

function updateItem(f: FieldSpec, i: number, v: unknown) {
  const next = [...listValue(f)]
  next[i] = v
  update(f, next)
}

/* ── Objects open / closed ── */

function isOpen(f: FieldSpec): boolean {
  if (f.key in openState) return openState[f.key]
  if (!f.collapsible) return true
  return !isEmptyValue(raw(f)) || countUnder(f) > 0
}

function toggleOpen(f: FieldSpec) {
  openState[f.key] = !isOpen(f)
}

/* ── Issues ── */

function fp(f: FieldSpec): string {
  return joinPath(props.path, f.key)
}

function itemPath(f: FieldSpec, i: number): string {
  return joinPath(fp(f), i)
}

function fieldIssues(f: FieldSpec): ValidationIssue[] {
  return issuesAt(props.issues, fp(f), true)
}

function own(f: FieldSpec): ValidationIssue[] {
  return issuesAt(props.issues, fp(f))
}

function itemIssues(f: FieldSpec, i: number): ValidationIssue[] {
  return issuesAt(props.issues, itemPath(f, i))
}

function hasError(f: FieldSpec): boolean {
  return fieldIssues(f).some(i => i.severity === 'error')
}

function countUnderPath(path: string): number {
  return issuesUnder(props.issues, path).length
}

function countUnder(f: FieldSpec): number {
  return countUnderPath(fp(f))
}
</script>
