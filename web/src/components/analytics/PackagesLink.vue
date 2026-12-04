<script setup lang="ts">
import { computed } from 'vue'
import type { JobSummary } from '../../types/api'
import { jobKernel } from '../../utils/jobs'
import AppButton from '../ui/AppButton.vue'

const props = defineProps<{
  job: JobSummary
  /** Kernel version of the job's packages in the repository, undefined when it has none. */
  kernel?: string
}>()

// A successful build without packages says why, so the missing button does not look like a glitch.
const missing = computed(() => {
  if (props.kernel || props.job.status !== 'Succeeded') return null
  return jobKernel(props.job)
    ? {
        text: 'replaced',
        title: 'The repository no longer has the packages of this build: a later build replaced them, and old kernels are cleaned up.',
      }
    : {
        text: 'version unknown',
        title: 'The build was started for the latest kernel and its log is gone, so it cannot be matched to packages.',
      }
})
</script>

<template>
  <AppButton v-if="kernel" size="small" :to="{ name: 'dashboard', query: { q: kernel } }">Packages</AppButton>
  <span v-else-if="missing" class="missing" :title="missing.title">{{ missing.text }}</span>
</template>

<style scoped>
.missing {
  align-self: center;
  padding: 0 8px;
  font-size: 0.75rem;
  color: var(--text-muted);
  font-style: italic;
  cursor: help;
}
</style>
