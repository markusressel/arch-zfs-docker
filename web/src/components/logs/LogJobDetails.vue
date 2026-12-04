<script setup lang="ts">
import { mdiMagnify } from '@mdi/js'
import { computed } from 'vue'
import { useDateFormat } from '../../composables/useDateFormat'
import { useNow } from '../../composables/useNow'
import type { JobStatus, JobSummary } from '../../types/api'
import { failureCategory } from '../../utils/failure'
import { formatAgo, formatDuration } from '../../utils/format'
import { buildRequest, buildTarget, isRemoval } from '../../utils/jobs'
import StatusPill, { type PillTone } from '../ui/StatusPill.vue'

const props = defineProps<{ jobName: string; job?: JobSummary }>()
const emit = defineEmits<{ find: [text: string] }>()

const tones: Record<JobStatus, PillTone> = { Succeeded: 'success', Running: 'running', Failed: 'error', Pending: 'warning' }

const now = useNow()
const dates = useDateFormat()

const target = computed(() => {
  const j = props.job
  if (!j) return ''
  return isRemoval(j) ? `remove ${j.package ?? 'package'}` : buildTarget(j)
})
const request = computed(() => (props.job && !isRemoval(props.job) ? buildRequest(props.job) : ''))
const duration = computed(() => {
  const j = props.job
  if (!j) return ''
  if (j.status === 'Running' && j.startTime) return formatDuration(Math.max(0, Math.floor((now.value - new Date(j.startTime).getTime()) / 1000)))
  return j.durationSec > 0 ? formatDuration(j.durationSec) : ''
})

/** The rows of the details grid; empty values are left out. */
const fields = computed(() => {
  const j = props.job
  if (!j) return []
  return [
    { label: 'Target', value: target.value },
    { label: 'Requested', value: request.value !== target.value ? request.value : '' },
    { label: 'Started', value: j.startTime ? `${formatAgo(j.startTime, now.value)} · ${dates.dateTime(j.startTime)}` : '' },
    { label: 'Finished', value: j.endTime ? `${formatAgo(j.endTime, now.value)} · ${dates.dateTime(j.endTime)}` : '' },
    { label: 'Duration', value: duration.value, mono: true },
    { label: 'Pod', value: j.podName ?? '', mono: true },
    { label: 'Namespace', value: j.namespace, mono: true },
  ].filter((f) => f.value)
})
</script>

<template>
  <div class="details">
    <div class="head">
      <code class="name">{{ jobName }}</code>
      <StatusPill v-if="job" :tone="tones[job.status]">{{ job.status }}</StatusPill>
    </div>
    <p v-if="!job" class="muted">No details: the job is no longer in the build list.</p>
    <dl v-else class="grid">
      <div v-for="f in fields" :key="f.label" class="field">
        <dt>{{ f.label }}</dt>
        <dd :class="{ mono: f.mono }">{{ f.value }}</dd>
      </div>
    </dl>
    <div v-if="job?.failure" class="failure">
      <strong>{{ failureCategory(job.failure).label }} failure:</strong>
      {{ job.failure.reason }}
      <div v-if="job.failure.evidence" class="evidence">
        <code>{{ job.failure.evidence }}</code>
        <v-btn size="x-small" variant="tonal" class="text-none" :prepend-icon="mdiMagnify" @click="emit('find', job.failure.evidence)">
          Find in log
        </v-btn>
      </div>
    </div>
  </div>
</template>

<style scoped>
.details {
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 0.8125rem;
}

.head {
  display: flex;
  align-items: center;
  gap: 12px;
}

.name {
  font-size: 0.875rem;
  font-weight: 600;
}

.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 4px 24px;
  margin: 0;
}

.grid dt {
  color: var(--text-muted);
  font-size: 0.6875rem;
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.grid dd {
  margin: 0;
}

.mono {
  font-family: var(--font-mono);
}

.muted {
  color: var(--text-muted);
  margin: 0;
}

.failure {
  padding: 8px 12px;
  border-left: 3px solid rgb(var(--v-theme-error));
  background: rgba(var(--v-theme-error), 0.08);
  border-radius: 4px;
}

.evidence {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 4px;
  flex-wrap: wrap;
}

.evidence code {
  font-family: var(--font-mono);
  word-break: break-all;
}
</style>
