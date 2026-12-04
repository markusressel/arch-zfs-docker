<script setup lang="ts">
import { computed } from 'vue'
import { useLogViewer } from '../../composables/useLogViewer'
import { useNow } from '../../composables/useNow'
import { RECENT_WINDOW, type Analytics, type RunStatus } from '../../utils/analytics'
import { shortDate } from '../../utils/chart'
import { formatAgo, formatDuration } from '../../utils/format'
import { buildTarget } from '../../utils/jobs'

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
  const f = a.failures
  // With more builds than the window, the headline is the latest builds and the history goes below.
  const windowed = a.finishedCount > RECENT_WINDOW
  const since = r.since ? ` since ${day(r.since)}` : ''
  return [
    {
      title: 'Success rate',
      value: pctText(windowed ? r.successRate : rate),
      detail: !a.finishedCount
        ? 'no finished builds'
        : windowed
          ? `${r.count - r.failed} of the last ${r.count} builds succeeded`
          : `${a.finishedCount - a.failedCount} of ${a.finishedCount} builds succeeded`,
      notes: windowed ? [`all time ${pctText(rate)}: ${a.finishedCount - a.failedCount} of ${a.finishedCount}${since}`] : since ? [since.trim()] : [],
      tone: toneOf(windowed ? r.successRate : rate),
      hint: windowed
        ? `The share of the latest ${RECENT_WINDOW} finished builds that succeeded, so old failures do not hide how things run now. ` +
          'The line below counts every build on record. Click to show the succeeded builds.'
        : 'Click to show the succeeded builds.',
      selected: props.status === 'Succeeded',
      action: a.finishedCount ? toggle('Succeeded') : undefined,
    },
    {
      title: 'Failed builds',
      value: String(a.failedCount),
      detail: !a.failedCount
        ? 'nothing to look at'
        : f.failingNow.length
          ? `latest ${f.failingNow.join(' and ')} build failed`
          : `last one ${formatAgo(f.last, now.value)}, fixed since`,
      notes: !a.failedCount
        ? []
        : [
            f.days <= 1 ? `all on ${day(f.first)}` : `${day(f.first)} to ${day(f.last)}, on ${f.days} days`,
            ...(f.busiestDay ? [`most on ${day(f.busiestDay.date)}: ${f.busiestDay.count}`] : []),
          ],
      tone: f.failingNow.length ? 'bad' : undefined,
      hint: 'Red only while the latest build of a kernel failed. Click to list the failed builds.',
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
        `Builds shorter than ${formatDuration(s.thresholdSec)} are left out: they found their packages already built.`,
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
