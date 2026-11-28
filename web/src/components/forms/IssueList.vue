<template>
  <div v-if="issues.length" :class="['cf-issues', { 'cf-issues--warning': !hasErrors }]" role="alert">
    <div class="cf-issues-title">
      <span>
        {{ issues.length }} issue{{ issues.length !== 1 ? 's' : '' }} to fix before saving
      </span>
      <span v-if="gatewayVersion" class="cf-issues-version">Goma {{ gatewayVersion }}</span>
    </div>
    <ul>
      <li v-for="(iss, i) in issues" :key="i">
        <span :class="['cf-issue-sev', iss.severity]">{{ iss.severity }}</span>
        <span v-if="iss.path" class="cf-issue-path">{{ prefix }}{{ iss.path }}</span>
        <span>{{ iss.message }}</span>
      </li>
    </ul>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { ValidationIssue } from '@/api/routes'
import './forms.css'

const props = withDefaults(
  defineProps<{
    issues: ValidationIssue[]
    gatewayVersion?: string
    /** Shown before each path, e.g. "config.". */
    prefix?: string
  }>(),
  { gatewayVersion: '', prefix: '' }
)

const hasErrors = computed(() => props.issues.some(i => i.severity === 'error'))
</script>
