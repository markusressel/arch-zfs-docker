<script setup lang="ts">
import { computed } from 'vue'
import type { JobSummary } from '../../types/api'
import { durationBuckets } from '../../utils/analytics'
import AppCard from '../ui/AppCard.vue'
import BarChart, { type Bar } from '../ui/BarChart.vue'

const props = defineProps<{ runs: JobSummary[]; selected?: string }>()
const emit = defineEmits<{ select: [bucket: string | undefined] }>()

const buckets = computed(() => durationBuckets(props.runs))
const total = computed(() => buckets.value.reduce((n, b) => n + b.count, 0))
const plural = (n: number) => `${n} build${n === 1 ? '' : 's'}`
const bars = computed<Bar[]>(() =>
  buckets.value.map((b) => ({
    key: b.label,
    value: b.count,
    label: b.label,
    showValue: true,
    selected: b.label === props.selected,
    parts: [
      { value: b.succeeded, tone: 'primary' },
      { value: b.failed, tone: 'danger' },
    ],
    tooltip: [
      `${plural(b.count)} took ${b.label}`,
      `${total.value ? Math.round((b.count / total.value) * 100) : 0}% of all ${plural(total.value)}`,
      `${b.succeeded} succeeded, ${b.failed} failed`,
      b.label === props.selected ? 'Click to show all builds again.' : 'Click to list them.',
    ],
  })),
)
const empty = computed(() => buckets.value.every((b) => b.count === 0))

const select = (bucket: string) => emit('select', bucket === props.selected ? undefined : bucket)
</script>

<template>
  <AppCard title="Duration distribution">
    <template #subtitle>Builds per duration range. Click a range to list its builds.</template>
    <p v-if="empty" class="muted empty">No finished builds match the filters.</p>
    <template v-else>
      <BarChart :bars="bars" max-bar-width="160px" y-title="Builds" x-title="Duration" clickable @select="select" />
      <div class="legend">
        <span><i class="ok" />Succeeded</span>
        <span><i class="fail" />Failed</span>
      </div>
    </template>
  </AppCard>
</template>

<style scoped>
.empty {
  margin-top: 16px;
}

.legend {
  display: flex;
  gap: 16px;
  margin-top: 12px;
  font-size: 0.75rem;
  color: var(--text-secondary);
}

i {
  display: inline-block;
  width: 10px;
  height: 10px;
  margin-right: 6px;
  border-radius: 2px;
  vertical-align: -1px;
}

.ok {
  background: var(--accent-blue);
}

.fail {
  background: var(--status-error);
}
</style>
