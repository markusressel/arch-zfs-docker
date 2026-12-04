<script setup lang="ts">
import { computed, ref } from 'vue'
import { useLogViewer } from '../../composables/useLogViewer'
import { useNow } from '../../composables/useNow'
import type { JobSummary } from '../../types/api'
import { durationDelta, type RunStatus } from '../../utils/analytics'
import { dateLabels, shortDate } from '../../utils/chart'
import { formatAgo, formatDuration } from '../../utils/format'
import { buildTarget } from '../../utils/jobs'
import AppCard from '../ui/AppCard.vue'
import BarChart, { type Bar } from '../ui/BarChart.vue'
import ChartLegend, { type LegendItem } from './ChartLegend.vue'

const MAX_RUNS = 40
/** Bars between two date labels at least, so they do not collide. */
const LABEL_GAP = 5

const props = defineProps<{
  /** Finished builds matching the filters, oldest first. */
  runs: JobSummary[]
  medianSec: number
  /** The status filter; the legend sets it. */
  status?: RunStatus
}>()
const emit = defineEmits<{ status: [status: RunStatus | undefined] }>()

const showMedian = ref(true)

const now = useNow()
const logViewer = useLogViewer()

const shown = computed(() => props.runs.filter((b) => b.durationSec > 0).slice(-MAX_RUNS))
const finishedAt = (b: JobSummary) => b.endTime ?? b.startTime
const labels = computed(() => dateLabels(shown.value.map(finishedAt), LABEL_GAP, shortDate))

function tooltip(b: JobSummary): string[] {
  const lines = [buildTarget(b)]
  const delta = durationDelta(b, props.medianSec)
  const vsMedian = delta === null || delta === 0 ? '' : `, ${Math.abs(delta)}% ${delta > 0 ? 'slower' : 'faster'} than the median`
  lines.push(`${b.status} after ${formatDuration(b.durationSec)}${vsMedian}`)
  if (b.failure) lines.push(`Cause: ${b.failure.category}, ${b.failure.reason}`)
  const at = finishedAt(b)
  if (at) lines.push(`Finished ${new Date(at).toLocaleString()} (${formatAgo(at, now.value)})`)
  lines.push('Click to open the log.')
  return lines
}

const bars = computed<Bar[]>(() =>
  shown.value.map((b, i) => ({
    key: b.name,
    value: b.durationSec,
    tooltip: tooltip(b),
    label: labels.value.get(i),
    tone: b.status === 'Failed' ? 'danger' : 'primary',
  })),
)
const reference = computed(() => (props.medianSec && showMedian.value ? { value: props.medianSec, label: `median ${formatDuration(props.medianSec)}` } : undefined))

const stats = computed(() => {
  const ok = shown.value.filter((b) => b.status === 'Succeeded')
  const failed = shown.value.length - ok.length
  const longest = ok.reduce<JobSummary | undefined>((a, b) => (!a || b.durationSec > a.durationSec ? b : a), undefined)
  const first = finishedAt(shown.value[0] ?? ({} as JobSummary))
  return [
    { label: 'Builds', value: String(shown.value.length) },
    { label: 'Succeeded', value: String(ok.length) },
    { label: 'Failed', value: String(failed) },
    { label: 'Median success', value: props.medianSec ? formatDuration(props.medianSec) : '-' },
    { label: 'Longest success', value: longest ? formatDuration(longest.durationSec) : '-' },
    { label: 'Since', value: first ? shortDate(new Date(first)) : '-' },
  ]
})

const legend = computed<LegendItem[]>(() => [
  { key: 'Succeeded', label: 'Succeeded', swatch: 'ok', isolated: props.status === 'Succeeded', hint: 'Show only the succeeded builds; click again for all' },
  { key: 'Failed', label: 'Failed', swatch: 'fail', isolated: props.status === 'Failed', hint: 'Show only the failed builds; click again for all' },
  ...(props.medianSec
    ? [{ key: 'median', label: 'Median of successful builds', swatch: 'median' as const, hidden: !showMedian.value, hint: 'Show or hide the median line' }]
    : []),
])
function onLegend(key: string) {
  if (key === 'median') showMedian.value = !showMedian.value
  else emit('status', props.status === key ? undefined : (key as RunStatus))
}
</script>

<template>
  <AppCard title="Build duration per run">
    <template #subtitle> Latest {{ shown.length }} matching builds, oldest to newest. Click a bar to open its log. </template>
    <p v-if="shown.length === 0" class="muted empty">No finished builds match the filters.</p>
    <template v-else>
      <dl class="stats">
        <div v-for="s in stats" :key="s.label">
          <dt>{{ s.label }}</dt>
          <dd>{{ s.value }}</dd>
        </div>
      </dl>
      <BarChart :bars="bars" kind="duration" y-title="Duration" x-title="Builds by end time, oldest to newest" clickable :reference="reference" @select="logViewer.open" />
      <ChartLegend :items="legend" @toggle="onLegend" />
    </template>
  </AppCard>
</template>

<style scoped>
.empty {
  margin-top: 16px;
}

.stats {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 32px;
  margin: 0;
}

.stats dt {
  font-size: 0.6875rem;
  color: var(--text-secondary);
}

.stats dd {
  margin: 0;
  font-size: 1rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}





</style>
