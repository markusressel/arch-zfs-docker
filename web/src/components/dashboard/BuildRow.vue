<script setup lang="ts">
import { computed } from 'vue'
import { useDateFormat } from '../../composables/useDateFormat'
import { useNow } from '../../composables/useNow'
import type { JobStatus, JobSummary } from '../../types/api'
import { estimateDuration, etaText, progressPercent } from '../../utils/estimate'
import { formatDuration } from '../../utils/format'
import { buildRequest, isFinished, isRemoval, jobKernel, jobZfs } from '../../utils/jobs'
import AppButton from '../ui/AppButton.vue'
import ProgressBar from '../ui/ProgressBar.vue'
import StatusPill, { type PillTone } from '../ui/StatusPill.vue'
import PackagesLink from '../analytics/PackagesLink.vue'

const props = defineProps<{
  job: JobSummary
  /** All known jobs (newest first), used to estimate the remaining time. */
  history: JobSummary[]
  /** Kernel version to filter the catalog by, set when the job's packages are in the repository. */
  packagesKernel?: string
  /** The kubectl helper only makes sense for jobs running in a cluster. */
  showKubectl?: boolean
}>()

const emit = defineEmits<{ logs: []; kubectl: []; delete: [] }>()

const tones: Record<JobStatus, PillTone> = {
  Succeeded: 'success',
  Running: 'running',
  Failed: 'error',
  Pending: 'warning',
}

const now = useNow()
const dates = useDateFormat()
const running = computed(() => props.job.status === 'Running' && !!props.job.startTime)
const finished = computed(() => isFinished(props.job))

const elapsed = computed(() => (running.value ? Math.max(0, Math.floor((now.value - new Date(props.job.startTime!).getTime()) / 1000)) : props.job.durationSec))
const estimate = computed(() => (running.value ? estimateDuration(props.history, props.job.variant) : 0))
const startedAt = computed(() => (props.job.startTime ? dates.time(props.job.startTime) : '-'))
const kernelLabel = computed(() => {
  if (isRemoval(props.job)) return `remove ${props.job.package ?? 'package'}`
  const { variant } = props.job
  const kernel = jobKernel(props.job)
  const zfs = jobZfs(props.job)
  if (!variant && !kernel && !zfs) return ''
  return [variant ? 'lts' : 'linux', kernel, zfs && `zfs ${zfs}`].filter(Boolean).join(' ')
})
const requestTitle = computed(() => (isRemoval(props.job) ? undefined : `Requested: ${buildRequest(props.job)}`))
</script>

<template>
  <tr>
    <td>
      <code>{{ job.name }}</code>
      <span v-if="job.archived" class="archived" title="The job was deleted. The build history keeps the build and its log.">archived</span>
      <div v-if="kernelLabel" class="muted small" :title="requestTitle">{{ kernelLabel }}</div>
      <div v-if="job.unsupportedKernel" class="unsupported small" title="Built with --enable-linux-experimental: OpenZFS does not support this kernel">
        unsupported kernel allowed
      </div>
    </td>
    <td>
      <StatusPill :tone="tones[job.status]">{{ job.status }}</StatusPill>
    </td>
    <td class="started">{{ startedAt }}</td>
    <td>
      <span class="duration">{{ running || job.durationSec > 0 ? formatDuration(elapsed) : '-' }}</span>
      <template v-if="running && estimate">
        <span class="eta">{{ etaText(elapsed, estimate) }}</span>
        <ProgressBar :percent="progressPercent(elapsed, estimate)" />
      </template>
    </td>
    <td>
      <div class="actions">
        <AppButton size="small" @click="emit('logs')">Logs</AppButton>
        <PackagesLink :job="job" :kernel="packagesKernel" />
        <AppButton v-if="showKubectl && !job.archived" size="small" @click="emit('kubectl')">kubectl</AppButton>
        <AppButton v-if="finished && !job.archived" size="small" @click="emit('delete')">Delete</AppButton>
      </div>
    </td>
  </tr>
</template>

<style scoped>
.archived {
  margin-left: 8px;
  padding: 0 6px;
  font-size: 0.6875rem;
  color: var(--text-secondary);
  border: 1px solid var(--border-color);
  border-radius: 999px;
  vertical-align: middle;
  cursor: help;
}

.started {
  color: var(--text-secondary);
}

.duration {
  display: inline-block;
  min-width: 9ch;
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.eta {
  display: block;
  font-size: 0.6875rem;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.actions {
  display: flex;
  gap: 6px;
  white-space: nowrap;
}

.unsupported {
  color: var(--status-warning);
}
</style>
