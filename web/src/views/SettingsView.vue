<script setup lang="ts">
import { mdiAlertCircleOutline, mdiCheck } from '@mdi/js'
import { computed, ref, watch } from 'vue'
import DisplaySettings from '../components/settings/DisplaySettings.vue'
import AppCard from '../components/ui/AppCard.vue'
import FormField from '../components/ui/FormField.vue'
import { useSettings } from '../composables/useSettings'
import type { SettingsUpdate } from '../types/api'

const INTERVALS = [
  ['1h', 'Every 1 hour'],
  ['3h', 'Every 3 hours'],
  ['6h', 'Every 6 hours (Default)'],
  ['12h', 'Every 12 hours'],
  ['24h', 'Every 24 hours (Daily)'],
  ['0', 'Disabled (Manual trigger only)'],
] as const

const { settings, save } = useSettings()

// Every setting applies as soon as it changes, like the display settings: the interval when picked, the build node on
// Enter or when the field loses focus. A short status next to the field says whether it was saved.
const interval = ref('6h')
const buildNode = ref('')
watch(
  settings,
  (s) => {
    if (!s) return
    interval.value = s.autoCheckInterval || '6h'
    buildNode.value = s.buildNode || ''
  },
  { immediate: true },
)

type Field = 'autoCheckInterval' | 'buildNode'
const status = ref<Partial<Record<Field, { ok: boolean; text: string }>>>({})
const timers: Partial<Record<Field, ReturnType<typeof setTimeout>>> = {}

async function apply(field: Field, value: string) {
  const s = settings.value
  if (!s) return
  const current = field === 'autoCheckInterval' ? s.autoCheckInterval || '6h' : s.buildNode || ''
  if (value === current) return
  const update: SettingsUpdate = { autoCheckInterval: s.autoCheckInterval || '6h', buildNode: s.buildNode || '', [field]: value }
  status.value = { ...status.value, [field]: { ok: true, text: 'Saving...' } }
  clearTimeout(timers[field])
  try {
    await save(update)
    status.value = { ...status.value, [field]: { ok: true, text: 'Saved' } }
    timers[field] = setTimeout(() => (status.value = { ...status.value, [field]: undefined }), 3000)
  } catch (err) {
    status.value = { ...status.value, [field]: { ok: false, text: `Not saved: ${err instanceof Error ? err.message : err}` } }
  }
}

const onInterval = (v: string) => {
  interval.value = v
  apply('autoCheckInterval', v)
}
const onBuildNode = () => apply('buildNode', buildNode.value.trim())

/** Values the server takes from its environment: shown, not editable here. */
const fixed = computed(() => [
  {
    label: 'Build runner',
    value: settings.value?.runner,
    env: 'BUILD_RUNNER',
    hint: 'Where builds run: kubernetes, or the local docker engine when no cluster is available (auto, kubernetes, docker).',
  },
  { label: 'Kubernetes namespace', value: settings.value?.namespace, env: 'K8S_NAMESPACE' },
  { label: 'Kubernetes dashboard URL', value: settings.value?.dashboardUrl, env: 'K8S_DASHBOARD_URL', hint: "Adds a link to the build job's kubectl dialog." },
  { label: 'Pacman repository name', value: settings.value?.repoName, env: 'REPO_NAME' },
])
</script>

<template>
  <div class="settings">
    <AppCard title="Service Settings">
      <template #subtitle>Stored on the server. Changes apply right away, without a restart.</template>

      <div class="d-flex flex-column ga-4 mt-2">
        <FormField>
          <v-select
            id="setting-interval"
            :model-value="interval"
            :items="INTERVALS.map(([value, title]) => ({ value, title }))"
            label="Upstream Auto-Check Interval"
            @update:model-value="onInterval"
          />
          <template #hint>
            How often the server checks the official Arch Linux repositories for new kernels.
            <span v-if="status.autoCheckInterval" class="status" :class="{ error: !status.autoCheckInterval.ok }">
              <v-icon :icon="status.autoCheckInterval.ok ? mdiCheck : mdiAlertCircleOutline" size="14" />
              {{ status.autoCheckInterval.text }}
            </span>
          </template>
        </FormField>

        <FormField>
          <v-text-field
            id="setting-build-node"
            v-model="buildNode"
            label="Target Build Node (nodeSelector)"
            placeholder="any node"
            persistent-placeholder
            @keydown.enter="onBuildNode"
            @blur="onBuildNode"
          />
          <template #hint>
            Pins build jobs to a Kubernetes node via <code>kubernetes.io/hostname</code>. Saved on Enter or when you leave the field.
            <span v-if="status.buildNode" class="status" :class="{ error: !status.buildNode.ok }">
              <v-icon :icon="status.buildNode.ok ? mdiCheck : mdiAlertCircleOutline" size="14" />
              {{ status.buildNode.text }}
            </span>
          </template>
        </FormField>
      </div>

      <h3 class="fixed-title">Set by the environment</h3>
      <p class="muted small">Change these in the container's environment variables; they take effect after a restart.</p>
      <dl class="fixed">
        <div v-for="f in fixed" :key="f.env" class="row" :title="f.hint">
          <dt>{{ f.label }}</dt>
          <dd>
            <span :class="{ muted: !f.value }">{{ f.value || 'not configured' }}</span>
            <code class="env">{{ f.env }}</code>
          </dd>
        </div>
      </dl>
    </AppCard>
    <DisplaySettings />
  </div>
</template>

<style scoped>
.settings {
  display: flex;
  flex-direction: column;
  gap: 24px;
  max-width: 650px;
  margin: 0 auto;
}

.status {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  margin-left: 6px;
  color: var(--status-success);
}

.status.error {
  color: var(--status-error);
}

.fixed-title {
  margin-top: 28px;
  font-size: 0.875rem;
  font-weight: 600;
}

.fixed {
  margin-top: 10px;
  border: 1px solid var(--border-color);
  border-radius: 6px;
}

.row {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  padding: 8px 12px;
  font-size: 0.875rem;
}

.row + .row {
  border-top: 1px solid var(--border-color);
}

dt {
  color: var(--text-secondary);
}

dd {
  display: flex;
  align-items: center;
  gap: 10px;
  text-align: right;
}

.env {
  font-size: 0.6875rem;
  color: var(--text-muted);
}
</style>
