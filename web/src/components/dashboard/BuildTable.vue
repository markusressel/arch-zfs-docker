<script setup lang="ts">
import { computed, ref } from 'vue'
import { useBuilds } from '../../composables/useBuilds'
import { useDialogs } from '../../composables/useDialogs'
import { useLogViewer } from '../../composables/useLogViewer'
import { usePackages } from '../../composables/usePackages'
import { useSettings } from '../../composables/useSettings'
import { useTableSort } from '../../composables/useTableSort'
import { packagesForJob } from '../../utils/packages'
import type { JobSummary } from '../../types/api'
import KubectlDialog from '../dialogs/KubectlDialog.vue'
import AppButton from '../ui/AppButton.vue'
import AppCard from '../ui/AppCard.vue'
import SortHeader from '../ui/SortHeader.vue'
import BuildRow from './BuildRow.vue'
import { vStickyScrollbar } from '../../directives/stickyScrollbar'

const { builds, finishedCount, refresh, remove, clearFinished } = useBuilds()
const { confirm, alert } = useDialogs()
const logViewer = useLogViewer()
const { packages } = usePackages()
const { settings } = useSettings()

// Unknown (settings not loaded yet) counts as Kubernetes, the primary runner.
const showKubectl = computed(() => !settings.value?.runner || settings.value.runner === 'kubernetes')

const packagesKernel = (job: JobSummary) => packagesForJob(job, packages.value)[0]?.kernelVersion

const kubectlJob = ref<JobSummary | null>(null)

// Active jobs first when sorted by status, ascending.
const statusRank: Record<JobSummary['status'], number> = { Running: 0, Pending: 1, Failed: 2, Succeeded: 3 }
// The default order is the API's: newest first.
const { sort, sorted, toggle, reset, isDefault } = useTableSort('builds', builds, {
  name: (j) => j.name,
  status: (j) => statusRank[j.status],
  started: (j) => j.startTime,
  duration: (j) => j.durationSec || undefined,
})

async function guarded(action: () => Promise<unknown>, failureTitle: string) {
  try {
    await action()
  } catch (err) {
    await alert(failureTitle, err instanceof Error ? err.message : String(err))
  }
}

async function onDelete(job: JobSummary) {
  const ok = await confirm({
    title: 'Delete build job?',
    message: 'Removes the job and its pod from the cluster. Built packages stay in the repository.',
    detail: job.name,
    confirmLabel: 'Delete',
    danger: true,
  })
  if (ok) await guarded(() => remove(job.name), 'Delete failed')
}

async function onClearFinished() {
  const n = finishedCount.value
  const ok = await confirm({
    title: 'Clear finished jobs?',
    message: `Removes ${n} succeeded/failed job${n === 1 ? '' : 's'} from the cluster. Running jobs and built packages are not affected.`,
    confirmLabel: 'Clear',
    danger: true,
  })
  if (ok) await guarded(clearFinished, 'Cleanup failed')
}
</script>

<template>
  <AppCard title="Build Pipeline History">
    <template #actions>
      <AppButton size="small" :disabled="isDefault" title="Back to the default order, newest first" @click="reset">Default order</AppButton>
      <AppButton size="small" :disabled="finishedCount === 0" @click="onClearFinished">Clear finished</AppButton>
      <AppButton size="small" @click="refresh">Refresh</AppButton>
    </template>

    <v-table v-sticky-scrollbar class="data-table">
      <thead>
        <tr>
          <SortHeader label="Job Name" column="name" :sort="sort" @toggle="toggle" />
          <SortHeader label="Status" column="status" :sort="sort" @toggle="toggle" />
          <SortHeader label="Started" column="started" :sort="sort" @toggle="toggle" />
          <SortHeader label="Duration" column="duration" :sort="sort" @toggle="toggle" />
          <th>Action</th>
        </tr>
      </thead>
      <tbody>
        <tr v-if="builds.length === 0">
          <td colspan="5" class="empty">No recent build jobs</td>
        </tr>
        <BuildRow
          v-for="job in sorted"
          :key="job.name"
          :job="job"
          :history="builds"
          :packages-kernel="packagesKernel(job)"
          :show-kubectl="showKubectl"
          @logs="logViewer.open(job.name)"
          @kubectl="kubectlJob = job"
          @delete="onDelete(job)"
        />
      </tbody>
    </v-table>

    <KubectlDialog v-if="kubectlJob" :job="kubectlJob" @close="kubectlJob = null" />
  </AppCard>
</template>
