<template>
  <div class="feature-off">
    <svg width="18" height="18" fill="none" stroke="currentColor" viewBox="0 0 24 24" class="feature-off-icon">
      <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
    </svg>
    <div class="feature-off-body">
      <div class="feature-off-title">{{ title }}</div>
      <div class="feature-off-text"><slot /></div>
      <button v-if="canEnable" class="btn btn-secondary btn-sm feature-off-btn" @click="$emit('enable')">
        Edit instance settings
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
defineProps<{ title: string; canEnable?: boolean }>()
defineEmits<{ enable: [] }>()
</script>

<style scoped>
.feature-off {
  display: flex;
  gap: 12px;
  padding: 16px;
  border: 1px dashed var(--border-input);
  border-radius: var(--radius);
  color: var(--text-secondary);
}

.feature-off-icon {
  flex-shrink: 0;
  color: var(--text-muted);
  margin-top: 1px;
}

.feature-off-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-primary);
  margin-bottom: 4px;
}

.feature-off-text {
  font-size: 13px;
  line-height: 1.6;
}

.feature-off-text :deep(code) {
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  font-size: 12px;
  background: var(--bg-tertiary);
  padding: 0 5px;
  border-radius: 4px;
  color: var(--text-primary);
}

.feature-off-btn {
  margin-top: 10px;
}
</style>
