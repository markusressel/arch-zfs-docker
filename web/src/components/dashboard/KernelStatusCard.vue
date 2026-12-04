<script setup lang="ts">
import { computed, ref } from 'vue'
import { useBuilds } from '../../composables/useBuilds'
import { useDateFormat } from '../../composables/useDateFormat'
import { useDialogs } from '../../composables/useDialogs'
import { useSettings } from '../../composables/useSettings'
import { useUpstream } from '../../composables/useUpstream'
import { useNow } from '../../composables/useNow'
import { describeInterval, formatAgo } from '../../utils/format'
import { activeBuild } from '../../utils/jobs'
import AppButton from '../ui/AppButton.vue'
import AppCard from '../ui/AppCard.vue'
import KernelStatusItem from './KernelStatusItem.vue'

const { variants, checkNow } = useUpstream()
const { builds, refresh: refreshBuilds } = useBuilds()
const { settings } = useSettings()
const dates = useDateFormat()
const { alert } = useDialogs()

const checking = ref(false)

const now = useNow()
// How long ago first, the exact time after it.
const lastChecked = computed(() => variants.value.reduce((max, v) => (v.checkedAt > max ? v.checkedAt : max), ''))

const activeJob = (variant: string) => activeBuild(builds.value, variant)

async function onCheckNow() {
  checking.value = true
  try {
    await checkNow()
    await refreshBuilds()
  } catch (err) {
    await alert('Check failed', err instanceof Error ? err.message : String(err))
  } finally {
    checking.value = false
  }
}
</script>

<template>
  <AppCard title="Upstream Sync">
    <template #subtitle>
      <template v-if="lastChecked">
        Last checked {{ formatAgo(lastChecked, now) }}
        <span class="muted exact">· {{ dates.dateTime(lastChecked) }}</span>
      </template>
      <template v-else>Waiting for first upstream check...</template>
    </template>
    <template #actions>
      <AppButton size="small" :disabled="checking" @click="onCheckNow">{{ checking ? 'Checking...' : 'Check Now' }}</AppButton>
    </template>

    <div class="grid">
      <KernelStatusItem v-for="v in variants" :key="v.kernelPkg" :status="v" :job="activeJob(v.variant)" :history="builds" />
    </div>
    <p class="muted small info">
      Compares the official Arch Linux kernel packages (<code>linux</code>,
      <code>linux-lts</code>) from <code>archlinux.org</code> with the newest ZFS package built here. ZFS is the OpenZFS release of that package, ZFS Tools the one of
      <code>zfs-utils</code>, which it requires exactly. Polled {{ describeInterval(settings?.autoCheckInterval) }}; a build job is dispatched
      automatically when a new kernel is released, or when <code>zfs-utils</code> moved to a newer OpenZFS release than the package.
    </p>
  </AppCard>
</template>

<style scoped>
.exact {
  font-size: 0.85em;
}

.grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
  gap: 16px;
}

.info {
  margin-top: 14px;
  line-height: 1.5;
}
</style>
