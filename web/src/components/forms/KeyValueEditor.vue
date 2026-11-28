<template>
  <div class="kv-editor">
    <div v-for="(row, i) in rows" :key="row.id" class="kv-row">
      <input
        v-model="row.key"
        class="form-input kv-input"
        :placeholder="keyPlaceholder || 'Key'"
        @input="emitRows"
      />
      <input
        v-model="row.value"
        class="form-input kv-input"
        :placeholder="valuePlaceholder || 'Value'"
        @input="emitRows"
      />
      <button type="button" class="btn btn-ghost btn-icon btn-sm" title="Remove" @click="removeRow(i)">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 6L6 18M6 6l12 12" /></svg>
      </button>
    </div>
    <p v-if="duplicateKeys.length" class="form-error">Duplicate key: {{ duplicateKeys.join(', ') }}</p>
    <button type="button" class="btn btn-secondary btn-sm" @click="addRow">+ Add</button>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { isObj } from './fieldSpec'

const props = defineProps<{
  modelValue: unknown
  keyPlaceholder?: string
  valuePlaceholder?: string
}>()

const emit = defineEmits<{ 'update:modelValue': [value: Record<string, string>] }>()

interface Row { id: number; key: string; value: string }

let nextId = 0
const rows = ref<Row[]>([])
let lastEmitted = ''

function toRows(v: unknown): Row[] {
  if (!isObj(v)) return []
  return Object.entries(v).map(([key, value]) => ({
    id: nextId++,
    key,
    value: value === null || value === undefined ? '' : typeof value === 'string' ? value : JSON.stringify(value),
  }))
}

function toObject(list: Row[]): Record<string, string> {
  const out: Record<string, string> = {}
  for (const r of list) {
    const k = r.key.trim()
    if (k) out[k] = r.value
  }
  return out
}

// Re-sync from outside (YAML edits, reset) but not from our own emits, so a
// half-typed row with an empty key is not wiped.
watch(
  () => props.modelValue,
  v => {
    const s = JSON.stringify(isObj(v) ? v : {})
    if (s === lastEmitted) return
    rows.value = toRows(v)
    lastEmitted = s
  },
  { immediate: true, deep: true }
)

const duplicateKeys = computed(() => {
  const seen = new Set<string>()
  const dup = new Set<string>()
  for (const r of rows.value) {
    const k = r.key.trim()
    if (!k) continue
    if (seen.has(k)) dup.add(k)
    seen.add(k)
  }
  return [...dup]
})

function emitRows() {
  const obj = toObject(rows.value)
  lastEmitted = JSON.stringify(obj)
  emit('update:modelValue', obj)
}

function addRow() {
  rows.value.push({ id: nextId++, key: '', value: '' })
}

function removeRow(i: number) {
  rows.value.splice(i, 1)
  emitRows()
}
</script>

<style scoped>
.kv-editor {
  display: flex;
  flex-direction: column;
  gap: 6px;
  align-items: flex-start;
}
.kv-row {
  display: grid;
  grid-template-columns: 1fr 1fr auto;
  gap: 6px;
  width: 100%;
  align-items: center;
}
.kv-input {
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  font-size: 12px;
}
</style>
