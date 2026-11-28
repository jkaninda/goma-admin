<template>
  <div class="be">
    <!-- Stable pool distribution -->
    <div v-if="stableShares.length > 1" class="be-dist">
      <div class="be-dist-label">Stable traffic split</div>
      <div class="be-dist-bar">
        <div
          v-for="s in stableShares"
          :key="s.index"
          class="be-dist-seg"
          :style="{ width: s.share + '%' }"
          :title="`${s.endpoint || 'backend ' + (s.index + 1)}: ${s.share.toFixed(1)}%`"
        >
          <span v-if="s.share >= 12">#{{ s.index + 1 }} {{ Math.round(s.share) }}%</span>
        </div>
      </div>
      <p v-if="stableAllZeroWeights" class="form-hint">No weights set: requests are spread evenly (round robin).</p>
    </div>

    <p v-for="(iss, n) in issuesAt(issues, path)" :key="'own' + n" :class="['sf-issue', iss.severity]">{{ iss.message }}</p>

    <div v-for="(b, i) in list" :key="i" class="be-card">
      <div class="be-card-header">
        <span class="sf-list-index">{{ i + 1 }}</span>
        <span :class="['badge', roleBadge(b)]">{{ roleLabel(b) }}</span>
        <span v-if="!isCanary(b) && stableShareOf(i) !== null" class="be-share">{{ Math.round(stableShareOf(i) || 0) }}% of stable traffic</span>
        <span v-if="countUnder(i)" class="sf-issue-count">{{ countUnder(i) }}</span>
        <div class="sf-list-actions">
          <button type="button" class="btn btn-ghost btn-icon btn-sm" title="Move up" :disabled="i === 0" @click="move(i, -1)">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 15l-6-6-6 6" /></svg>
          </button>
          <button type="button" class="btn btn-ghost btn-icon btn-sm" title="Move down" :disabled="i === list.length - 1" @click="move(i, 1)">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 9l6 6 6-6" /></svg>
          </button>
          <button type="button" class="btn btn-ghost btn-icon btn-sm" title="Remove backend" @click="remove(i)">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 6L6 18M6 6l12 12" /></svg>
          </button>
        </div>
      </div>
      <p v-for="(iss, n) in issuesAt(issues, bp(i))" :key="'b' + n" :class="['sf-issue', iss.severity]">{{ iss.message }}</p>

      <div class="be-grid">
        <div class="be-endpoint">
          <label class="form-label sf-label-block">Endpoint<span class="sf-req">*</span><code class="sf-key">endpoint</code></label>
          <input
            :class="['form-input', 'sf-mono', { 'sf-invalid': errAt(bp(i) + '.endpoint') }]"
            :value="str(b, 'endpoint')"
            placeholder="http://backend:8080"
            @input="setKey(i, 'endpoint', ev($event) || undefined)"
          />
          <IssueLines :list="issuesAt(issues, bp(i) + '.endpoint')" />
        </div>
        <div>
          <label class="form-label sf-label-block">Weight<code class="sf-key">weight</code></label>
          <input
            type="number"
            min="0"
            :class="['form-input', { 'sf-invalid': errAt(bp(i) + '.weight') }]"
            :value="str(b, 'weight')"
            :placeholder="isCanary(b) && bool(b, 'exclusive') ? 'unused' : '0'"
            @input="setNumber(i, 'weight', ev($event))"
          />
          <IssueLines :list="issuesAt(issues, bp(i) + '.weight')" />
        </div>
      </div>

      <!-- Canary -->
      <div class="be-canary">
        <div class="be-canary-header">
          <span class="sf-label">Canary match rules <code class="sf-key">match</code></span>
          <button type="button" class="btn btn-secondary btn-sm" @click="addMatch(i)">+ Add condition</button>
        </div>
        <p v-if="!matches(b).length" class="form-hint">
          No conditions: a stable backend that takes part in the weighted pool for every request.
        </p>
        <template v-else>
          <p class="form-hint">A request must satisfy <strong>all</strong> conditions to reach this backend; add another backend to match on any one of several.</p>
          <div v-for="(m, j) in matches(b)" :key="j" class="be-match">
            <select
              :class="['form-select', { 'sf-invalid': errAt(mp(i, j) + '.source') }]"
              :value="str(m, 'source')"
              @change="setMatch(i, j, 'source', ev($event))"
            >
              <option value="" disabled>source</option>
              <option v-for="o in withCurrent(MATCH_SOURCES, str(m, 'source'))" :key="o.value" :value="o.value">{{ o.label }}</option>
            </select>
            <input
              :class="['form-input', 'sf-mono', { 'sf-invalid': errAt(mp(i, j) + '.name') }]"
              :value="str(m, 'name')"
              :disabled="str(m, 'source') === 'ip'"
              :placeholder="namePlaceholder(str(m, 'source'))"
              @input="setMatch(i, j, 'name', ev($event))"
            />
            <select
              :class="['form-select', { 'sf-invalid': errAt(mp(i, j) + '.operator') }]"
              :value="str(m, 'operator')"
              @change="setMatch(i, j, 'operator', ev($event))"
            >
              <option value="" disabled>operator</option>
              <option v-for="o in withCurrent(MATCH_OPERATORS, str(m, 'operator'))" :key="o.value" :value="o.value">{{ o.label }}</option>
            </select>
            <input
              :class="['form-input', 'sf-mono', { 'sf-invalid': errAt(mp(i, j) + '.value') }]"
              :value="str(m, 'value')"
              :placeholder="str(m, 'operator') === 'in' ? 'a,b,c' : str(m, 'source') === 'ip' ? '10.0.0.0/8' : 'value'"
              @input="setMatch(i, j, 'value', ev($event))"
            />
            <button type="button" class="btn btn-ghost btn-icon btn-sm" title="Remove condition" @click="removeMatch(i, j)">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 6L6 18M6 6l12 12" /></svg>
            </button>
            <IssueLines class="be-match-issues" :list="issuesUnder(issues, mp(i, j))" with-path :strip="mp(i, j) + '.'" />
          </div>

          <div class="be-grid be-canary-opts">
            <div class="sf-toggle-row">
              <button
                type="button"
                :class="['toggle-btn', { active: bool(b, 'exclusive') }]"
                @click="setKey(i, 'exclusive', bool(b, 'exclusive') ? undefined : true)"
              >
                <span class="toggle-slider"></span>
              </button>
              <span class="sf-label">Exclusive <code class="sf-key">exclusive</code></span>
            </div>
            <div v-if="bool(b, 'exclusive')">
              <label class="form-label sf-label-block">Priority<code class="sf-key">priority</code></label>
              <input
                type="number"
                class="form-input"
                :value="str(b, 'priority')"
                placeholder="0"
                @input="setNumber(i, 'priority', ev($event))"
              />
            </div>
          </div>
          <p class="form-hint">
            <template v-if="bool(b, 'exclusive')">Matching requests all go to this backend. When several exclusive canaries match, the highest priority wins.</template>
            <template v-else>Matching requests join the stable backends in a weighted pool, so this backend gets weight / (sum of weights) of them.</template>
          </p>
        </template>
      </div>
    </div>

    <button type="button" class="btn btn-secondary btn-sm" @click="add">+ Add backend</button>
  </div>
</template>

<script setup lang="ts">
import { computed, defineComponent, h, type PropType } from 'vue'
import {
  type Obj,
  type ValidationIssue,
  type FieldOption,
  getField,
  setField,
  isObj,
  issuesAt,
  issuesUnder,
  joinPath,
} from './fieldSpec'
import { MATCH_OPERATORS, MATCH_SOURCES } from './routeSpecs'
import './forms.css'

const props = withDefaults(
  defineProps<{
    modelValue: unknown
    issues?: ValidationIssue[]
    path?: string
  }>(),
  { issues: () => [], path: 'backends' }
)

const emit = defineEmits<{ 'update:modelValue': [value: unknown[]] }>()

/** Inline issue lines, optionally prefixed with the sub-path. */
const IssueLines = defineComponent({
  props: {
    list: { type: Array as PropType<ValidationIssue[]>, required: true },
    withPath: Boolean,
    strip: { type: String, default: '' },
  },
  setup(p) {
    return () =>
      p.list.length
        ? h(
            'div',
            p.list.map(iss =>
              h('p', { class: ['sf-issue', iss.severity] }, [
                p.withPath && iss.path ? h('code', { class: 'sf-key' }, iss.path.slice(p.strip.length) + ': ') : null,
                iss.message,
              ])
            )
          )
        : null
  },
})

const list = computed<Obj[]>(() => {
  const v = props.modelValue
  return Array.isArray(v) ? v.map(b => (isObj(b) ? b : { endpoint: String(b ?? '') })) : []
})

/* ── Read helpers ── */

function str(o: Obj, key: string): string {
  const v = getField(o, key)
  return v === undefined || v === null ? '' : String(v)
}

function bool(o: Obj, key: string): boolean {
  return getField(o, key) === true
}

function matches(b: Obj): Obj[] {
  const m = getField(b, 'match')
  return Array.isArray(m) ? m.map(x => (isObj(x) ? x : {})) : []
}

function isCanary(b: Obj): boolean {
  return matches(b).length > 0
}

function roleLabel(b: Obj): string {
  if (!isCanary(b)) return 'Stable'
  return bool(b, 'exclusive') ? 'Canary · exclusive' : 'Canary · pooled'
}

function roleBadge(b: Obj): string {
  return isCanary(b) ? 'badge-warning' : 'badge-info'
}

function namePlaceholder(source: string): string {
  switch (source) {
    case 'header': return 'X-Canary'
    case 'cookie': return 'beta_user'
    case 'query': return 'version'
    case 'ip': return 'not used for ip'
    default: return 'name'
  }
}

function withCurrent(options: FieldOption[], cur: string): { value: string; label: string }[] {
  const out = options.map(o => ({ value: o.value, label: o.label || o.value }))
  if (cur && !out.some(o => o.value === cur)) out.push({ value: cur, label: `${cur} (invalid)` })
  return out
}

function ev(e: Event): string {
  return (e.target as HTMLInputElement | HTMLSelectElement).value
}

/* ── Stable pool shares ── */

const stableShares = computed(() => {
  const stable = list.value
    .map((b, index) => ({ index, endpoint: str(b, 'endpoint'), weight: Number(getField(b, 'weight')) || 0 }))
    .filter((_, i) => !isCanary(list.value[i]))
  const total = stable.reduce((s, b) => s + b.weight, 0)
  return stable.map(b => ({
    ...b,
    share: total > 0 ? (b.weight / total) * 100 : 100 / (stable.length || 1),
  }))
})

const stableAllZeroWeights = computed(() => stableShares.value.every(s => s.weight === 0))

function stableShareOf(i: number): number | null {
  if (stableShares.value.length < 2) return null
  return stableShares.value.find(s => s.index === i)?.share ?? null
}

/* ── Issues ── */

function bp(i: number): string {
  return joinPath(props.path, i)
}

function mp(i: number, j: number): string {
  return joinPath(joinPath(bp(i), 'match'), j)
}

function errAt(path: string): boolean {
  return issuesAt(props.issues, path).some(i => i.severity === 'error')
}

function countUnder(i: number): number {
  return issuesUnder(props.issues, bp(i)).length
}

/* ── Writes (unknown keys on each backend / condition are preserved) ── */

function commit(next: Obj[]) {
  emit('update:modelValue', next)
}

function setKey(i: number, key: string, value: unknown) {
  const next = [...list.value]
  next[i] = setField(next[i], key, value)
  commit(next)
}

function setNumber(i: number, key: string, text: string) {
  if (text.trim() === '') return setKey(i, key, undefined)
  const n = Number(text)
  setKey(i, key, Number.isFinite(n) ? n : text)
}

function setMatches(i: number, ms: Obj[]) {
  const next = [...list.value]
  let b = setField(next[i], 'match', ms)
  // Exclusive and priority only mean something on a canary.
  if (!ms.length) {
    b = setField(b, 'exclusive', undefined)
    b = setField(b, 'priority', undefined)
  }
  next[i] = b
  commit(next)
}

function setMatch(i: number, j: number, key: string, value: string) {
  const ms = [...matches(list.value[i])]
  ms[j] = setField(ms[j], key, value === '' ? undefined : value)
  if (key === 'source' && value === 'ip') ms[j] = setField(ms[j], 'name', undefined)
  setMatches(i, ms)
}

function addMatch(i: number) {
  setMatches(i, [...matches(list.value[i]), { source: 'header', name: '', operator: 'equals', value: '' }])
}

function removeMatch(i: number, j: number) {
  const ms = [...matches(list.value[i])]
  ms.splice(j, 1)
  setMatches(i, ms)
}

function add() {
  commit([...list.value, { endpoint: '' }])
}

function remove(i: number) {
  const next = [...list.value]
  next.splice(i, 1)
  commit(next)
}

function move(i: number, delta: number) {
  const next = [...list.value]
  const [b] = next.splice(i, 1)
  next.splice(i + delta, 0, b)
  commit(next)
}
</script>

<style scoped>
.be {
  display: flex;
  flex-direction: column;
  gap: 10px;
  align-items: stretch;
}
.be > .btn {
  align-self: flex-start;
}
.be-dist-label {
  font-size: 12px;
  color: var(--text-tertiary);
  margin-bottom: 4px;
}
.be-dist-bar {
  display: flex;
  height: 22px;
  border-radius: var(--radius-sm);
  overflow: hidden;
  background: var(--bg-tertiary);
}
.be-dist-seg {
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 10.5px;
  font-weight: 600;
  color: #fff;
  background: var(--primary-600);
  border-right: 2px solid var(--bg-primary);
  white-space: nowrap;
  overflow: hidden;
}
.be-dist-seg:nth-child(2n) {
  background: var(--primary-400);
}
.be-dist-seg:last-child {
  border-right: none;
}
.be-card {
  border: 1px solid var(--border-primary);
  border-radius: var(--radius);
  background: var(--bg-secondary);
  padding: 10px 12px 12px;
}
.be-card-header {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}
.be-share {
  font-size: 12px;
  color: var(--text-muted);
}
.be-grid {
  display: grid;
  grid-template-columns: minmax(0, 3fr) minmax(0, 1fr);
  gap: 10px 14px;
}
.be-canary {
  margin-top: 12px;
  padding-top: 10px;
  border-top: 1px dashed var(--border-primary);
}
.be-canary-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 4px;
}
.be-match {
  display: grid;
  grid-template-columns: 120px minmax(0, 1fr) 130px minmax(0, 1fr) auto;
  gap: 6px;
  align-items: center;
  margin-top: 6px;
}
.be-match .form-input,
.be-match .form-select {
  font-size: 12.5px;
  padding-top: 6px;
  padding-bottom: 6px;
}
.be-match-issues {
  grid-column: 1 / -1;
}
.be-canary-opts {
  margin-top: 10px;
  align-items: end;
}
@media (max-width: 720px) {
  .be-match {
    grid-template-columns: 1fr 1fr;
  }
  .be-grid {
    grid-template-columns: 1fr;
  }
}
</style>
