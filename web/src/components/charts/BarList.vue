<template>
  <div class="bar-list">
    <div v-if="!rows.length" class="bl-empty">{{ emptyText }}</div>
    <div
      v-for="row in rows"
      :key="row.key"
      class="bl-row"
      :title="`${row.key}: ${format(row.value)}${total ? ` (${share(row.value)})` : ''}`"
    >
      <div class="bl-bar" :style="{ width: barWidth(row.value) + '%', background: color }"></div>
      <span class="bl-label">
        <span v-if="labelPrefix" class="bl-prefix">{{ labelPrefix(row.key) }}</span>{{ row.key || '(empty)' }}
      </span>
      <span class="bl-value">{{ format(row.value) }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { CountMetric } from '@/api/metrics'

const props = withDefaults(
  defineProps<{
    items: CountMetric[] | null | undefined
    limit?: number
    format?: (v: number) => string
    color?: string
    emptyText?: string
    labelPrefix?: (key: string) => string
  }>(),
  {
    limit: 8,
    format: (v: number) => String(Math.round(v)),
    color: 'var(--primary-500)',
    emptyText: 'No data',
  }
)

const rows = computed(() => (props.items || []).slice(0, props.limit))
const max = computed(() => rows.value.reduce((m, r) => Math.max(m, r.value), 0))
const total = computed(() => (props.items || []).reduce((s, r) => s + r.value, 0))

function barWidth(v: number): number {
  return max.value > 0 ? Math.max(1, (v / max.value) * 100) : 0
}

function share(v: number): string {
  return total.value ? `${((v / total.value) * 100).toFixed(1)}%` : ''
}
</script>

<style scoped>
.bar-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.bl-empty {
  font-size: 13px;
  color: var(--text-muted);
  padding: 8px 0;
}

.bl-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 5px 8px;
  font-size: 13px;
  border-radius: var(--radius-sm);
  overflow: hidden;
}

.bl-row:hover {
  background: var(--bg-hover);
}

.bl-bar {
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  opacity: 0.16;
  border-radius: 0 4px 4px 0;
  pointer-events: none;
}

.bl-label {
  position: relative;
  color: var(--text-primary);
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.bl-prefix {
  margin-right: 6px;
  font-family: inherit;
}

.bl-value {
  position: relative;
  color: var(--text-secondary);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}
</style>
