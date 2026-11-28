<template>
  <div class="form-group secret-field">
    <label class="form-label" :for="id">{{ label }}</label>
    <component
      :is="multiline ? 'textarea' : 'input'"
      :id="id"
      :value="clear ? '' : modelValue"
      :class="[multiline ? 'form-textarea' : 'form-input', { 'input-error': !!error }]"
      :type="multiline ? undefined : 'password'"
      autocomplete="new-password"
      spellcheck="false"
      :disabled="clear"
      :placeholder="clear ? 'Will be removed on save' : (stored ? 'Stored. Leave blank to keep it.' : placeholder)"
      @input="$emit('update:modelValue', ($event.target as HTMLInputElement).value)"
    />
    <div v-if="stored" class="secret-meta">
      <span class="badge badge-success secret-badge">Stored</span>
      <label class="secret-clear">
        <input
          type="checkbox"
          class="form-checkbox"
          :checked="clear"
          @change="$emit('update:clear', ($event.target as HTMLInputElement).checked)"
        />
        Remove the stored value
      </label>
    </div>
    <span v-if="error" class="form-error">{{ error }}</span>
    <span v-else-if="hint" class="form-hint">{{ hint }}</span>
  </div>
</template>

<script setup lang="ts">
withDefaults(
  defineProps<{
    id: string
    label: string
    modelValue?: string
    /** True when the server already holds a value. */
    stored: boolean
    clear?: boolean
    placeholder?: string
    hint?: string
    error?: string
    multiline?: boolean
  }>(),
  { modelValue: '', clear: false, placeholder: '', hint: '', error: '', multiline: false }
)

defineEmits<{
  'update:modelValue': [value: string]
  'update:clear': [value: boolean]
}>()
</script>

<style scoped>
.secret-meta {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 6px;
}

.secret-badge {
  font-size: 11px;
  padding: 1px 8px;
}

.secret-clear {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-secondary);
  cursor: pointer;
}

.form-checkbox {
  width: 14px;
  height: 14px;
  accent-color: var(--danger-600);
  cursor: pointer;
}

.input-error {
  border-color: var(--danger-500);
}

.form-hint {
  display: block;
  font-size: 11px;
  color: var(--text-muted);
  margin-top: 2px;
}
</style>
