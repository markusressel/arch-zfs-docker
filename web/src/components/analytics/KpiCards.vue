<script setup lang="ts">
import { computed } from 'vue'
import { useLogViewer } from '../../composables/useLogViewer'
import { useNow } from '../../composables/useNow'
import type { Analytics, RunStatus } from '../../utils/analytics'
import { shortDate } from '../../utils/chart'
import { formatAgo, formatDuration } from '../../utils/format'
import { buildTarget } from '../../utils/jobs'
import Sparkline from '../ui/Sparkline.vue'

const props = defineProps<{ analytics: Analytics; status?: RunStatus }>()
const emit = defineEmits<{ status: [status: RunStatus | undefined] }>()

const now = useNow()
const logViewer = useLogViewer()

type Tone = 'ok' | 'warn' | 'bad' | undefined

interface Kpi {
  title: string
  value: string
  detail: string
  /** Smaller lines under the detail: how the value came about. */
  notes?: string[]
  tone?: Tone
  hint?: string
  /** History drawn faintly behind the text, oldest first. */
  trend?: { values: number[]; max?: number }
  selected?: boolean
  action?: () => void
}

const pctText = (v: number | null) => (v === null ? '-' : `${v}%`)
const toneOf = (v: number | null): Tone => (v === null ? undefined : v >= 80 ? 'ok' : v >= 50 ? 'warn' : 'bad')
const day = (iso?: string) => (iso ? shortDate(new Date(iso)) : '-')

const toggle = (s: RunStatus) => () => emit('status', props.status === s ? undefined : s)

const kpis = computed<Kpi[]>(() => {
  const a = props.analytics
  const rate = a.successRate
  const last = a.lastSuccess
  const s = a.medianSample
  const r = a.recent
  // With builds older than the window, the headline is the last days and the history goes below.
  const windowed = r.count > 0 && r.count < a.finishedCount
  const since = a.since ? ` since ${day(a.since)}` : ''
  const lastDays = `in the last ${r.days} days`
  return [
    {
      title: 'Success rate',
      value: pctText(windowed ? r.successRate : rate),
      detail: !a.finishedCount
        ? 'no finished builds'
        : windowed
          ? `${r.count - r.failed} of ${r.count} builds ${lastDays}`
          : `${a.finishedCount - a.failedCount} of ${a.finishedCount} builds${since}`,
      notes: windowed ? [`all time ${pctText(rate)}: ${a.finishedCount - a.failedCount} of ${a.finishedCount}${since}`] : [],
      tone: toneOf(windowed ? r.successRate : rate),
      trend: { values: a.trends.successRate, max: 100 },
      hint:
        `The share of the builds of the last ${r.days} days that succeeded, so old failures do not hide how things run now; ` +
        `the line below counts every build on record. The line behind shows the rate over the ${r.days} days up to each build. ` +
        'Click to show the succeeded builds.',
      selected: props.status === 'Succeeded',
      action: a.finishedCount ? toggle('Succeeded') : undefined,
    },
    {
      title: 'Failed builds',
      value: String(windowed ? r.failed : a.failedCount),
      detail: windowed ? lastDays : `of ${a.finishedCount} builds${since}`,
      notes: [
        ...(a.failingNow.length
          ? [`latest ${a.failingNow.join(' and ')} build failed`]
          : a.lastFailureAt
            ? [`last one ${formatAgo(a.lastFailureAt, now.value)}, fixed since`]
            : []),
        ...(windowed ? [`all time ${a.failedCount}${since}`] : []),
      ],
      tone: a.failingNow.length ? 'bad' : undefined,
      trend: { values: a.trends.failuresPerWeek },
      hint:
        `Failed builds of the last ${r.days} days; red only while the latest build of a kernel failed. ` +
        'The line behind shows the failures per week. Click to list the failed builds.',
      selected: props.status === 'Failed',
      action: a.failedCount ? toggle('Failed') : undefined,
    },
    {
      title: 'Typical build time',
      value: a.medianBuildSec ? formatDuration(a.medianBuildSec) : '-',
      detail: s.count ? `median of ${s.count} successful build${s.count === 1 ? '' : 's'}` : 'no successful build yet',
      notes: [
        ...(s.count > 1 ? [`range ${formatDuration(s.minSec)} to ${formatDuration(s.maxSec)}`] : []),
        ...(s.skipped ? [`${s.skipped} under ${formatDuration(s.thresholdSec)} left out: nothing compiled`] : []),
      ],
      hint:
        'The middle duration of the successful builds in the selected kernel, from the start to the end of the job. ' +
        `Builds shorter than ${formatDuration(s.thresholdSec)} are left out: they found their packages already built. ` +
        'The line behind shows the median of every 5 builds in a row.',
      trend: { values: a.trends.buildSec },
    },
    {
      title: 'Last success',
      value: last ? formatAgo(last.endTime, now.value) : '-',
      detail: last ? buildTarget(last) : 'none on record',
      tone: last ? undefined : 'bad',
      hint: 'Open the log of this build',
      action: last ? () => logViewer.open(last.name) : undefined,
    },
  ]
})
</script>

<template>
  <div class="grid">
    <component
      :is="k.action ? 'button' : 'div'"
      v-for="k in kpis"
      :key="k.title"
      :type="k.action ? 'button' : undefined"
      class="kpi"
      :class="[k.tone, { clickable: !!k.action, selected: k.selected }]"
      :title="k.hint"
      :aria-pressed="k.action && k.selected !== undefined ? k.selected : undefined"
      @click="k.action?.()"
    >
      <Sparkline v-if="k.trend" class="trend" :values="k.trend.values" :max="k.trend.max" />
      <div class="title">{{ k.title }}</div>
      <div class="value">{{ k.value }}</div>
      <div class="detail">{{ k.detail }}</div>
      <div v-for="n in k.notes" :key="n" class="note">{{ n }}</div>
    </component>
  </div>
</template>

<style scoped>
.grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 16px;
}

.kpi {
  position: relative;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  justify-content: flex-start;
  padding: 16px 18px;
  text-align: left;
  font: inherit;
  color: inherit;
  background: var(--bg-secondary);
  border: 1px solid var(--border-color);
  border-radius: 8px;
}

/* The trend sits in the lower part of the card, soft enough for the text on top to stay readable. */
.trend {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  height: 45% !important;
  color: var(--accent-blue);
  opacity: 0.3;
  filter: blur(1.5px);
  pointer-events: none;
}

.ok .trend {
  color: var(--status-success);
}

.warn .trend {
  color: var(--status-warning);
}

.bad .trend {
  color: var(--status-error);
}

.kpi > :not(.trend) {
  position: relative;
}

.kpi.clickable {
  cursor: pointer;
  transition: border-color 0.15s;
}

.kpi.clickable:hover,
.kpi.clickable:focus-visible {
  border-color: var(--text-muted);
}

.kpi.selected {
  border-color: var(--accent-blue);
  background: rgba(var(--v-theme-primary), 0.06);
}

.title {
  margin-bottom: 8px;
  font-size: 0.8125rem;
  color: var(--text-secondary);
  text-transform: uppercase;
  letter-spacing: 0.05em;
}

.value {
  font-size: 1.5rem;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.ok .value {
  color: var(--status-success);
}

.warn .value {
  color: var(--status-warning);
}

.bad .value {
  color: var(--status-error);
}

.detail {
  margin-top: 4px;
  font-size: 0.75rem;
  color: var(--text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.note {
  margin-top: 2px;
  font-size: 0.6875rem;
  color: var(--text-muted);
}
</style>
