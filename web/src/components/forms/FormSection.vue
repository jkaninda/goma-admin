<template>
  <section class="cf-section">
    <button type="button" class="cf-section-header" :aria-expanded="isOpen" @click="toggle">
      <svg :class="['sf-chevron', { open: isOpen }]" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M9 6l6 6-6 6" /></svg>
      <span class="cf-section-title">{{ title }}</span>
      <span v-if="summary" class="cf-section-summary">{{ summary }}</span>
      <span v-if="issueCount" class="sf-issue-count">{{ issueCount }}</span>
    </button>
    <div v-if="isOpen" class="cf-section-body">
      <slot />
    </div>
  </section>
</template>

<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import './forms.css'

const props = withDefaults(
  defineProps<{
    title: string
    /** One-line description of the current value, shown in the header. */
    summary?: string
    issueCount?: number
    defaultOpen?: boolean
  }>(),
  { summary: '', issueCount: 0, defaultOpen: false }
)

const userToggled = ref<boolean | null>(null)

// Open automatically when a validation issue lands in the section.
watch(
  () => props.issueCount,
  (n, old) => {
    if (n > (old ?? 0) && userToggled.value === false) userToggled.value = null
  }
)

const isOpen = computed(() => {
  if (userToggled.value !== null) return userToggled.value
  return props.defaultOpen || props.issueCount > 0
})

function toggle() {
  userToggled.value = !isOpen.value
}
</script>
