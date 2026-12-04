<script setup lang="ts">
import { computed, ref } from 'vue'
import { formatDurationTick, niceTicks } from '../../utils/chart'

export type BarTone = 'primary' | 'danger'

export interface BarPart {
  value: number
  tone: BarTone
}

export interface Bar {
  key: string
  value: number
  /** Lines of the tooltip; the first one is its heading. */
  tooltip?: string[]
  /** Accessible name of the bar (a clickable bar is a button). Defaults to the tooltip. */
  ariaLabel?: string
  /** Label below the bar. */
  label?: string
  /** Show the numeric value above the bar. */
  showValue?: boolean
  tone?: BarTone
  /** Stacked segments from the bottom up, instead of one bar of `tone`. Their values add up to `value`. */
  parts?: BarPart[]
  selected?: boolean
}

const props = withDefaults(
  defineProps<{
    bars: Bar[]
    maxBarWidth?: string
    /** Bars are buttons that emit `select`. */
    clickable?: boolean
    /** Dashed horizontal line, e.g. the median. */
    reference?: { value: number; label: string }
    /** What the values are: the y axis gets round counts or round durations. */
    kind?: 'count' | 'duration'
    /** Titles of the axes. */
    yTitle?: string
    xTitle?: string
  }>(),
  { maxBarWidth: '48px', kind: 'count', yTitle: undefined, xTitle: undefined, reference: undefined },
)

const emit = defineEmits<{ select: [key: string] }>()

const ticks = computed(() => niceTicks(Math.max(props.reference?.value ?? 0, ...props.bars.map((b) => b.value)), props.kind))
const top = computed(() => ticks.value[ticks.value.length - 1])
const pct = (value: number) => `${(value / top.value) * 100}%`
const tickLabel = (v: number) => (props.kind === 'duration' ? formatDurationTick(v) : String(v))
const anySelected = computed(() => props.bars.some((b) => b.selected))
const partsOf = (bar: Bar): BarPart[] => bar.parts?.filter((p) => p.value > 0) ?? [{ value: bar.value, tone: bar.tone ?? 'primary' }]

// The tooltip of the bar under the pointer or with the keyboard focus, placed above it and kept inside the chart.
const plot = ref<HTMLElement | null>(null)
const hover = ref<{ bar: Bar; x: number; y: number; flip: 'left' | 'right' | 'center' } | null>(null)
function show(bar: Bar, ev: Event) {
  if (!bar.tooltip?.length || !plot.value) return
  const col = (ev.currentTarget as HTMLElement).getBoundingClientRect()
  const box = plot.value.getBoundingClientRect()
  const x = col.left + col.width / 2 - box.left
  const barTop = box.height * (1 - bar.value / top.value)
  const flip = x < 120 ? 'left' : x > box.width - 120 ? 'right' : 'center'
  hover.value = { bar, x, y: barTop, flip }
}
const hide = () => (hover.value = null)
</script>

<template>
  <div class="chart">
    <div v-if="yTitle" class="y-title">{{ yTitle }}</div>
    <div class="y-axis" aria-hidden="true">
      <span v-for="t in ticks" :key="t" :style="{ bottom: pct(t) }">{{ tickLabel(t) }}</span>
    </div>
    <div ref="plot" class="plot" @mouseleave="hide">
      <div v-for="t in ticks.slice(1)" :key="t" class="grid" :style="{ bottom: pct(t) }" aria-hidden="true" />
      <div v-if="reference && reference.value > 0" class="reference" :style="{ bottom: pct(reference.value) }">
        <span>{{ reference.label }}</span>
      </div>
      <component
        :is="clickable ? 'button' : 'div'"
        v-for="bar in bars"
        :key="bar.key"
        :type="clickable ? 'button' : undefined"
        class="col"
        :class="{ clickable, selected: bar.selected, dimmed: anySelected && !bar.selected }"
        :style="{ maxWidth: maxBarWidth }"
        :aria-label="bar.ariaLabel ?? bar.tooltip?.join('. ')"
        @mouseenter="show(bar, $event)"
        @focus="show(bar, $event)"
        @blur="hide"
        @click="clickable && emit('select', bar.key)"
      >
        <span v-if="bar.showValue" class="value">{{ bar.value }}</span>
        <div class="stack" :style="{ height: pct(bar.value) }">
          <div v-for="(part, i) in partsOf(bar)" :key="i" class="bar" :class="part.tone" :style="{ flexGrow: part.value }" />
        </div>
        <span v-if="bar.label" class="label">{{ bar.label }}</span>
      </component>
      <div
        v-if="hover"
        class="tooltip"
        :class="hover.flip"
        :style="{ left: `${hover.x}px`, bottom: `calc(100% - ${hover.y}px + 8px)` }"
        role="tooltip"
      >
        <strong>{{ hover.bar.tooltip![0] }}</strong>
        <span v-for="(line, i) in hover.bar.tooltip!.slice(1)" :key="i">{{ line }}</span>
      </div>
    </div>
    <div v-if="xTitle" class="x-title">{{ xTitle }}</div>
  </div>
</template>

<style scoped>
.chart {
  display: grid;
  grid-template-columns: auto 44px 1fr;
  margin-top: 16px;
}

.y-title {
  grid-row: 1;
  grid-column: 1;
  align-self: center;
  margin-bottom: 22px;
  writing-mode: vertical-rl;
  transform: rotate(180deg);
  font-size: 0.6875rem;
  color: var(--text-secondary);
}

.y-axis {
  grid-row: 1;
  grid-column: 2;
  position: relative;
  height: 180px;
  margin-top: 16px;
}

.y-axis span {
  position: absolute;
  right: 8px;
  transform: translateY(50%);
  font-size: 0.625rem;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.plot {
  grid-row: 1;
  grid-column: 3;
  position: relative;
  display: flex;
  align-items: flex-end;
  gap: 4px;
  height: 180px;
  margin-top: 16px;
  margin-bottom: 22px;
  border-bottom: 1px solid var(--border-color);
}

.x-title {
  grid-row: 2;
  grid-column: 3;
  text-align: center;
  font-size: 0.6875rem;
  color: var(--text-secondary);
}

.grid {
  position: absolute;
  left: 0;
  right: 0;
  border-top: 1px solid var(--border-color);
  opacity: 0.5;
  pointer-events: none;
}

.reference {
  position: absolute;
  left: 0;
  right: 0;
  border-top: 1px dashed var(--text-muted);
  pointer-events: none;
  z-index: 1;
}

.reference span {
  position: absolute;
  right: 0;
  top: -18px;
  padding: 0 4px;
  font-size: 0.6875rem;
  color: var(--text-secondary);
  background: var(--bg-secondary);
}

.col {
  flex: 1;
  min-width: 6px;
  height: 100%;
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
  align-items: center;
  position: relative;
  padding: 0;
  border: none;
  background: none;
  font: inherit;
  color: inherit;
}

.col.clickable {
  cursor: pointer;
}

.col:hover .stack,
.col:focus-visible .stack {
  filter: brightness(1.3);
}

.col.dimmed {
  opacity: 0.35;
}

.col.selected .stack {
  outline: 2px solid var(--text-primary);
  outline-offset: 1px;
  border-radius: 4px 4px 0 0;
}

.stack {
  width: 100%;
  min-height: 2px;
  display: flex;
  flex-direction: column-reverse;
  gap: 2px;
}

.bar {
  min-height: 2px;
  background: var(--accent-blue);
}

.stack > .bar:last-child {
  border-radius: 4px 4px 0 0;
}

.bar.danger {
  background: var(--status-error);
}

.value {
  margin-bottom: 2px;
  font-size: 0.6875rem;
  color: var(--text-secondary);
  font-variant-numeric: tabular-nums;
}

.label {
  position: absolute;
  bottom: -20px;
  font-size: 0.625rem;
  color: var(--text-muted);
  white-space: nowrap;
}

.tooltip {
  position: absolute;
  z-index: 2;
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 160px;
  max-width: 280px;
  padding: 8px 10px;
  font-size: 0.75rem;
  line-height: 1.35;
  color: var(--text-secondary);
  background: rgb(var(--v-theme-surface-light));
  border: 1px solid var(--border-color);
  border-radius: 6px;
  box-shadow: 0 4px 12px rgb(0 0 0 / 0.25);
  pointer-events: none;
  transform: translateX(-50%);
}

.tooltip.left {
  transform: translateX(-12px);
}

.tooltip.right {
  transform: translateX(calc(-100% + 12px));
}

.tooltip strong {
  color: var(--text-primary);
  font-weight: 600;
}
</style>
