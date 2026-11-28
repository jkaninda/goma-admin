<template>
  <div class="status-bar">
    <div v-if="!total" class="sb-empty">No requests yet</div>
    <template v-else>
      <svg class="sb-svg" viewBox="0 0 1000 12" preserveAspectRatio="none" role="img" aria-label="Requests by status class">
        <rect
          v-for="seg in segments"
          :key="seg.key"
          :x="seg.x"
          y="0"
          :width="seg.w"
          height="12"
          rx="4"
          :fill="seg.color"
        >
          <title>{{ seg.key }}: {{ seg.value }} ({{ seg.pct }}%)</title>
        </rect>
      </svg>
      <div class="sb-legend">
        <span v-for="seg in segments" :key="seg.key" class="sb-legend-item">
          <span class="sb-swatch" :style="{ background: seg.color }"></span>
          <span class="sb-key">{{ seg.key }}</span>
          <span class="sb-val">{{ formatNumber(seg.value) }} · {{ seg.pct }}%</span>
        </span>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { formatNumber } from '@/utils/format'

const props = defineProps<{ classes: Record<string, number> | null | undefined }>()

const COLORS: Record<string, string> = {
  '1xx': 'var(--text-muted)',
  '2xx': 'var(--success-500)',
  '3xx': 'var(--primary-500)',
  '4xx': 'var(--warning-500)',
  '5xx': 'var(--danger-500)',
}

const total = computed(() => Object.values(props.classes || {}).reduce((s, v) => s + v, 0))

const segments = computed(() => {
  const entries = Object.entries(props.classes || {})
    .filter(([, v]) => v > 0)
    .sort(([a], [b]) => a.localeCompare(b))
  const gap = 4
  const usable = 1000 - gap * Math.max(0, entries.length - 1)
  let x = 0
  return entries.map(([key, value]) => {
    const w = Math.max(4, (value / total.value) * usable)
    const seg = {
      key,
      value,
      x,
      w,
      pct: Number(((value / total.value) * 100).toFixed(1)),
      color: COLORS[key] || 'var(--text-tertiary)',
    }
    x += w + gap
    return seg
  })
})
</script>

<style scoped>
.sb-empty {
  font-size: 13px;
  color: var(--text-muted);
}

.sb-svg {
  display: block;
  width: 100%;
  height: 12px;
}

.sb-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 16px;
  margin-top: 10px;
  font-size: 12px;
}

.sb-legend-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.sb-swatch {
  width: 10px;
  height: 10px;
  border-radius: 3px;
}

.sb-key {
  font-weight: 600;
  color: var(--text-primary);
}

.sb-val {
  color: var(--text-muted);
}
</style>
