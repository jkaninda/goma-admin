<template>
  <div>
    <div :class="['input-host-container', 'tag-input', { 'tag-input--invalid': invalid }]" @click="focusInput">
      <div class="host-list">
        <span v-for="(item, index) in items" :key="index + ':' + item" class="host-chip">
          <span class="tag-text">{{ item }}</span>
          <button
            v-if="items.length > 1 && ordered && index > 0"
            type="button"
            class="host-remove-btn"
            title="Move earlier"
            @click.stop="move(index, -1)"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M15 18l-6-6 6-6" /></svg>
          </button>
          <button type="button" class="host-remove-btn" title="Remove" @click.stop="remove(index)">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <line x1="18" y1="6" x2="6" y2="18"></line>
              <line x1="6" y1="6" x2="18" y2="18"></line>
            </svg>
          </button>
        </span>
        <input
          ref="inputRef"
          v-model="draft"
          class="host-input-field"
          type="text"
          :inputmode="numeric ? 'numeric' : undefined"
          :placeholder="items.length ? '' : placeholder || 'Type and press Enter'"
          @keydown="onKeydown"
          @input="onInput"
          @blur="commit"
        />
      </div>
    </div>
    <div v-if="remainingSuggestions.length" class="tag-suggestions">
      <button
        v-for="s in remainingSuggestions"
        :key="s.value"
        type="button"
        class="tag-suggestion"
        @click="add(s.value)"
      >
        + {{ s.label || s.value }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'
import type { FieldOption } from './fieldSpec'

const props = withDefaults(
  defineProps<{
    modelValue: unknown[] | undefined
    numeric?: boolean
    placeholder?: string
    suggestions?: FieldOption[]
    invalid?: boolean
    /** Show a "move earlier" control: order matters for this list. */
    ordered?: boolean
    /** Split typed text on spaces too (hosts). */
    splitOnSpace?: boolean
  }>(),
  { numeric: false, ordered: false, splitOnSpace: false }
)

const emit = defineEmits<{ 'update:modelValue': [value: unknown[]] }>()

const inputRef = ref<HTMLInputElement>()
const draft = ref('')

const items = computed<unknown[]>(() => (Array.isArray(props.modelValue) ? props.modelValue : []))

const remainingSuggestions = computed(() =>
  (props.suggestions || []).filter(s => !items.value.map(String).includes(s.value))
)

function focusInput() {
  inputRef.value?.focus()
}

function convert(raw: string): unknown | null {
  const s = raw.trim()
  if (!s) return null
  if (props.numeric) {
    const n = Number(s)
    return Number.isFinite(n) ? n : null
  }
  return s
}

function addAll(raws: string[]) {
  const next = [...items.value]
  for (const raw of raws) {
    const v = convert(raw)
    if (v === null || next.some(i => String(i) === String(v))) continue
    next.push(v)
  }
  if (next.length !== items.value.length) emit('update:modelValue', next)
}

function add(raw: string) {
  addAll([raw])
}

function commit() {
  if (!draft.value.trim()) return
  addAll(draft.value.split(props.splitOnSpace ? /[,\s]+/ : ','))
  draft.value = ''
}

function remove(index: number) {
  const next = [...items.value]
  next.splice(index, 1)
  emit('update:modelValue', next)
}

function move(index: number, delta: number) {
  const next = [...items.value]
  const [it] = next.splice(index, 1)
  next.splice(index + delta, 0, it)
  emit('update:modelValue', next)
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Enter') {
    e.preventDefault()
    commit()
  } else if (e.key === ' ' && props.splitOnSpace && draft.value.trim()) {
    e.preventDefault()
    commit()
  } else if (e.key === 'Backspace' && !draft.value && items.value.length) {
    e.preventDefault()
    remove(items.value.length - 1)
  }
}

// Comma (and, for hosts, space) commits on every keyboard, including mobile.
function onInput() {
  const v = draft.value
  if (v.endsWith(',') || (props.splitOnSpace && v.endsWith(' ') && v.trim())) commit()
}
</script>

<style scoped>
.tag-input {
  min-height: 40px;
  cursor: text;
}
.tag-input--invalid {
  border-color: var(--danger-500);
}
.tag-text {
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  font-size: 12px;
}
.tag-suggestions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 6px;
}
.tag-suggestion {
  font-size: 11px;
  font-family: inherit;
  padding: 2px 8px;
  border-radius: var(--radius-sm);
  border: 1px dashed var(--border-input);
  background: transparent;
  color: var(--text-tertiary);
  cursor: pointer;
}
.tag-suggestion:hover {
  color: var(--text-primary);
  border-color: var(--border-focus);
}
</style>
