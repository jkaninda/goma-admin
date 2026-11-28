<template>
  <div class="line-chart">
    <div v-if="series.length > 1" class="lc-legend">
      <span v-for="s in series" :key="s.name" class="lc-legend-item">
        <span class="lc-swatch" :style="{ background: s.color }"></span>{{ s.name }}
      </span>
    </div>

    <div v-if="!count" class="lc-empty" :style="{ height: height + 'px' }">{{ emptyText }}</div>

    <div v-else class="lc-body">
      <div class="lc-yaxis" :style="{ height: height + 'px' }">
        <span>{{ format(yMax) }}</span>
        <span>{{ format(yMax / 2) }}</span>
        <span>{{ format(0) }}</span>
      </div>
      <div class="lc-plot-wrap">
        <div
          ref="plotRef"
          class="lc-plot"
          :style="{ height: height + 'px' }"
          @mousemove="onMove"
          @mouseleave="hover = -1"
        >
          <svg :viewBox="`0 0 ${W} ${height}`" preserveAspectRatio="none" class="lc-svg" role="img" :aria-label="ariaLabel">
            <line v-for="g in 3" :key="g" x1="0" :x2="W" :y1="(g - 1) * height / 2" :y2="(g - 1) * height / 2" class="lc-grid" vector-effect="non-scaling-stroke" />
            <line
              v-for="m in markerIdx"
              :key="'m' + m"
              :x1="xAt(m)" :x2="xAt(m)" y1="0" :y2="height"
              class="lc-marker"
              vector-effect="non-scaling-stroke"
            />
            <template v-for="s in series" :key="s.name">
              <path v-if="series.length === 1" :d="areaPath(s.values)" :fill="s.color" class="lc-area" />
              <path :d="linePath(s.values)" :stroke="s.color" class="lc-line" vector-effect="non-scaling-stroke" />
            </template>
          </svg>

          <template v-if="hover >= 0">
            <div class="lc-crosshair" :style="{ left: pct(hover) + '%' }"></div>
            <span
              v-for="s in series"
              :key="'d' + s.name"
              class="lc-dot"
              :style="{ left: pct(hover) + '%', top: yPct(s.values[hover] ?? 0) + '%', background: s.color }"
            ></span>
            <div class="lc-tooltip" :class="{ 'lc-tooltip-left': pct(hover) > 60 }" :style="{ left: pct(hover) + '%' }">
              <div class="lc-tooltip-time">{{ formatTime(times[hover]) }}</div>
              <div v-for="s in series" :key="'t' + s.name" class="lc-tooltip-row">
                <span class="lc-swatch" :style="{ background: s.color }"></span>
                <span class="lc-tooltip-name">{{ s.name }}</span>
                <span class="lc-tooltip-val">{{ format(s.values[hover] ?? 0) }}</span>
              </div>
              <div v-if="markerIdx.includes(hover)" class="lc-tooltip-note">Gateway restarted</div>
            </div>
          </template>
        </div>
        <div class="lc-xaxis">
          <span>{{ formatTime(times[0]) }}</span>
          <span v-if="count > 2">{{ formatTime(times[Math.floor((count - 1) / 2)]) }}</span>
          <span>{{ formatTime(times[count - 1]) }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'

export interface LineSeries {
  name: string
  values: number[]
  /** A CSS color, e.g. 'var(--primary-500)'. */
  color: string
}

const props = withDefaults(
  defineProps<{
    times: (string | number)[]
    series: LineSeries[]
    height?: number
    format?: (v: number) => string
    /** Indexes to mark with a dashed line, e.g. gateway restarts. */
    markers?: number[]
    /** Show dates, not just times, on the axis (long ranges). */
    showDate?: boolean
    emptyText?: string
    ariaLabel?: string
  }>(),
  {
    height: 140,
    format: (v: number) => String(Number(v.toFixed(2))),
    markers: () => [],
    showDate: false,
    emptyText: 'No data yet',
    ariaLabel: 'Line chart',
  }
)

const W = 1000
const plotRef = ref<HTMLElement>()
const hover = ref(-1)

const count = computed(() => props.times.length)
const markerIdx = computed(() => props.markers.filter((m) => m >= 0 && m < count.value))

const yMax = computed(() => {
  let max = 0
  for (const s of props.series) for (const v of s.values) if (v > max) max = v
  return niceCeil(max)
})

function niceCeil(v: number): number {
  if (v <= 0) return 1
  const exp = Math.pow(10, Math.floor(Math.log10(v)))
  const f = v / exp
  const nice = f <= 1 ? 1 : f <= 2 ? 2 : f <= 2.5 ? 2.5 : f <= 5 ? 5 : 10
  return nice * exp
}

function xAt(i: number): number {
  return count.value <= 1 ? W / 2 : (i / (count.value - 1)) * W
}

function yAt(v: number): number {
  return props.height - (Math.max(0, v) / yMax.value) * (props.height - 2) - 1
}

function pct(i: number): number {
  return (xAt(i) / W) * 100
}

function yPct(v: number): number {
  return (yAt(v) / props.height) * 100
}

function linePath(values: number[]): string {
  if (!values.length) return ''
  if (values.length === 1) {
    const y = yAt(values[0])
    return `M0,${y} L${W},${y}`
  }
  return values.map((v, i) => `${i ? 'L' : 'M'}${xAt(i).toFixed(1)},${yAt(v).toFixed(1)}`).join(' ')
}

function areaPath(values: number[]): string {
  if (values.length < 2) return ''
  return `${linePath(values)} L${xAt(values.length - 1)},${props.height} L0,${props.height} Z`
}

function onMove(e: MouseEvent) {
  const el = plotRef.value
  if (!el || !count.value) return
  const rect = el.getBoundingClientRect()
  const ratio = Math.min(1, Math.max(0, (e.clientX - rect.left) / rect.width))
  hover.value = count.value <= 1 ? 0 : Math.round(ratio * (count.value - 1))
}

function formatTime(t: string | number | undefined): string {
  if (t == null) return ''
  const d = new Date(t)
  if (isNaN(d.getTime())) return String(t)
  const time = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  return props.showDate ? `${d.toLocaleDateString([], { month: 'short', day: 'numeric' })} ${time}` : time
}
</script>

<style scoped>
.line-chart {
  width: 100%;
}

.lc-legend {
  display: flex;
  gap: 14px;
  margin-bottom: 8px;
  font-size: 12px;
  color: var(--text-secondary);
}

.lc-legend-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.lc-swatch {
  display: inline-block;
  width: 10px;
  height: 3px;
  border-radius: 2px;
  flex-shrink: 0;
}

.lc-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 13px;
  color: var(--text-muted);
  background: var(--bg-tertiary);
  border-radius: var(--radius);
}

.lc-body {
  display: flex;
  gap: 8px;
}

.lc-yaxis {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  align-items: flex-end;
  font-size: 10px;
  color: var(--text-muted);
  min-width: 36px;
  line-height: 1;
}

.lc-plot-wrap {
  flex: 1;
  min-width: 0;
}

.lc-plot {
  position: relative;
  cursor: crosshair;
}

.lc-svg {
  display: block;
  width: 100%;
  height: 100%;
  overflow: visible;
}

.lc-grid {
  stroke: var(--border-primary);
  stroke-width: 1;
}

.lc-marker {
  stroke: var(--warning-500);
  stroke-width: 1;
  stroke-dasharray: 3 3;
}

.lc-line {
  fill: none;
  stroke-width: 2;
  stroke-linejoin: round;
  stroke-linecap: round;
}

.lc-area {
  opacity: 0.12;
}

.lc-crosshair {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 1px;
  background: var(--text-muted);
  pointer-events: none;
}

.lc-dot {
  position: absolute;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  transform: translate(-50%, -50%);
  box-shadow: 0 0 0 2px var(--bg-primary);
  pointer-events: none;
}

.lc-tooltip {
  position: absolute;
  top: 4px;
  transform: translateX(10px);
  background: var(--bg-primary);
  border: 1px solid var(--border-primary);
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-md);
  padding: 6px 10px;
  font-size: 12px;
  color: var(--text-primary);
  pointer-events: none;
  white-space: nowrap;
  z-index: 5;
}

.lc-tooltip-left {
  transform: translateX(calc(-100% - 10px));
}

.lc-tooltip-time {
  color: var(--text-muted);
  font-size: 11px;
  margin-bottom: 2px;
}

.lc-tooltip-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.lc-tooltip-name {
  color: var(--text-secondary);
}

.lc-tooltip-val {
  margin-left: auto;
  padding-left: 12px;
  font-weight: 600;
}

.lc-tooltip-note {
  margin-top: 2px;
  font-size: 11px;
  color: var(--warning-600);
}

.lc-xaxis {
  display: flex;
  justify-content: space-between;
  font-size: 10px;
  color: var(--text-muted);
  margin-top: 4px;
}
</style>
