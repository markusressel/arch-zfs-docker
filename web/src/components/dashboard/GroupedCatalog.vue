<script setup lang="ts">
import { mdiAlertOutline, mdiDownload, mdiMinus } from '@mdi/js'
import { computed } from 'vue'
import { useDateFormat } from '../../composables/useDateFormat'
import { useLogViewer } from '../../composables/useLogViewer'
import type { JobSummary, PackageInfo, VariantStatus } from '../../types/api'
import { groupCatalog, setFiles, utilsFiles, type ModuleSet, type UtilsSet } from '../../utils/catalog'
import { activeBuild } from '../../utils/jobs'
import { findBuildForPackage } from '../../utils/packages'
import AppButton from '../ui/AppButton.vue'
import { vStickyScrollbar } from '../../directives/stickyScrollbar'

const props = defineProps<{
  packages: PackageInfo[]
  /** Packages matching the search; sets without one are hidden. Undefined without a search. */
  matching?: PackageInfo[]
  upstream: VariantStatus[]
  builds: JobSummary[]
}>()

const logViewer = useLogViewer()
const dates = useDateFormat()

const grouped = computed(() => groupCatalog(props.packages, props.upstream))
const shown = computed(() => {
  const m = props.matching && new Set(props.matching.map((p) => p.filename))
  const keep = (files: PackageInfo[]) => !m || files.some((p) => m.has(p.filename))
  return {
    kernels: grouped.value.kernels
      .map((k) => ({ ...k, sets: k.sets.filter((s) => keep(setFiles(s))), missingKernel: m ? undefined : k.missingKernel }))
      .filter((k) => k.sets.length || k.missingKernel),
    utils: grouped.value.utils.filter((u) => keep(utilsFiles(u))),
  }
})

const buildOf = (files: PackageInfo[]) => {
  for (const p of files) {
    const job = findBuildForPackage(p, props.builds)
    if (job) return job
  }
  return undefined
}
const building = (variant: string) => activeBuild(props.builds, variant)

/** The parts of a set a client installs, and whether the repository has them. */
function parts(s: ModuleSet) {
  return [
    { label: 'module', file: s.module, hint: 'No module package for this kernel and OpenZFS release' },
    { label: 'headers', file: s.headers, hint: 'No headers package: only needed to build against the module' },
    {
      label: 'zfs-utils',
      file: s.utils,
      // Without the userspace tools of the same release the module cannot be installed.
      warn: !s.utils,
      hint: `zfs-utils ${s.zfsVersion} is not in the repository: clients cannot install this module`,
    },
  ]
}
const utilsParts = (u: UtilsSet) => [
  { label: 'zfs-utils', file: u.utils, warn: !u.utils, hint: 'Missing: the modules of this release cannot be installed' },
  { label: 'debug', file: u.debug, hint: 'No debug symbols for this release' },
]
</script>

<template>
  <div class="grouped">
    <p v-if="!shown.kernels.length && !shown.utils.length" class="muted empty">No packages match the filter</p>

    <section v-for="k in shown.kernels" :key="k.variant" class="group">
      <header class="group-head">
        <h3>{{ k.kernelPkg }}</h3>
        <span v-if="k.upstream" class="muted small">Arch Linux ships {{ k.upstream.upstreamKernel }}</span>
      </header>
      <v-table v-sticky-scrollbar class="data-table grouped-table">
        <colgroup>
          <col class="c-first" />
          <col class="c-second" />
          <col class="c-parts" />
          <col class="c-built" />
          <col class="c-action" />
        </colgroup>
        <thead>
          <tr>
            <th>Kernel</th>
            <th>OpenZFS</th>
            <th title="Click a package to download it">Packages</th>
            <th>Built</th>
            <th>Action</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="k.missingKernel" class="missing-row">
            <td>
              <span class="kernel">{{ k.missingKernel }}</span>
              <span class="tag current">current</span>
            </td>
            <td class="muted">-</td>
            <td>
              <span v-if="building(k.variant)" class="part building">building now</span>
              <span v-else class="part warn" title="Arch Linux ships this kernel, the repository has no module for it yet">
                <v-icon :icon="mdiAlertOutline" size="14" />
                not built yet
              </span>
            </td>
            <td class="muted">-</td>
            <td>
              <div class="actions">
                <AppButton v-if="building(k.variant)" size="small" @click="logViewer.open(building(k.variant)!.name)">Watch log</AppButton>
                <AppButton v-else size="small" :to="{ name: 'builds', query: { ...(k.variant ? { variant: k.variant } : {}), kernel: k.missingKernel } }">
                  Build
                </AppButton>
              </div>
            </td>
          </tr>
          <tr v-for="s in k.sets" :key="s.key" :class="{ stale: !s.current }">
            <td>
              <span class="kernel">{{ s.kernelVersion }}</span>
              <span v-if="s.current" class="tag current" title="The kernel Arch Linux currently ships">current</span>
            </td>
            <td>
              <code>{{ s.zfsVersion }}</code>
              <span v-if="!s.newestZfs" class="tag" title="A newer OpenZFS release is in the repository">older</span>
            </td>
            <td>
              <div class="parts">
                <template v-for="p in parts(s)" :key="p.label">
                  <a v-if="p.file" class="part" :href="p.file.downloadUrl" download :title="`Download ${p.file.filename} (${p.file.sizeHuman})`">
                    <v-icon :icon="mdiDownload" size="14" />
                    {{ p.label }}
                  </a>
                  <span v-else class="part absent" :class="{ warn: p.warn }" :title="p.hint">
                    <v-icon :icon="p.warn ? mdiAlertOutline : mdiMinus" size="14" />
                    {{ p.label }}
                  </span>
                </template>
              </div>
            </td>
            <td class="built">{{ dates.date(s.builtAt) }}</td>
            <td>
              <div class="actions">
                <AppButton v-if="buildOf(setFiles(s))" size="small" @click="logViewer.open(buildOf(setFiles(s))!.name)">Build log</AppButton>
              </div>
            </td>
          </tr>
        </tbody>
      </v-table>
    </section>

    <section v-if="shown.utils.length" class="group">
      <header class="group-head">
        <h3>zfs-utils</h3>
        <span class="muted small">Userspace tools (zpool, zfs) for every kernel; a client needs the release of its module</span>
      </header>
      <v-table v-sticky-scrollbar class="data-table grouped-table">
        <colgroup>
          <col class="c-first" />
          <col class="c-second" />
          <col class="c-parts" />
          <col class="c-built" />
          <col class="c-action" />
        </colgroup>
        <thead>
          <tr>
            <th>OpenZFS</th>
            <th>Needed by</th>
            <th title="Click a package to download it">Packages</th>
            <th>Built</th>
            <th>Action</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="u in shown.utils" :key="u.version">
            <td>
              <code>{{ u.version }}</code>
            </td>
            <td :class="{ muted: !u.usedBy }" :title="u.usedBy ? 'Module packages of this OpenZFS release in the repository' : 'No module of this release is left: it can be removed'">
              {{ u.usedBy ? `${u.usedBy} module${u.usedBy === 1 ? '' : 's'}` : 'no module' }}
            </td>
            <td>
              <div class="parts">
                <template v-for="p in utilsParts(u)" :key="p.label">
                  <a v-if="p.file" class="part" :href="p.file.downloadUrl" download :title="`Download ${p.file.filename} (${p.file.sizeHuman})`">
                    <v-icon :icon="mdiDownload" size="14" />
                    {{ p.label }}
                  </a>
                  <span v-else class="part absent" :class="{ warn: p.warn }" :title="p.hint">
                    <v-icon :icon="p.warn ? mdiAlertOutline : mdiMinus" size="14" />
                    {{ p.label }}
                  </span>
                </template>
              </div>
            </td>
            <td class="built">{{ dates.date(u.builtAt) }}</td>
            <td>
              <div class="actions">
                <AppButton v-if="buildOf(utilsFiles(u))" size="small" @click="logViewer.open(buildOf(utilsFiles(u))!.name)">Build log</AppButton>
              </div>
            </td>
          </tr>
        </tbody>
      </v-table>
    </section>
  </div>
</template>

<style scoped>
.grouped {
  display: flex;
  flex-direction: column;
  gap: 24px;
}

.group-head {
  display: flex;
  align-items: baseline;
  gap: 12px;
  margin-bottom: 8px;
}

.group-head h3 {
  font-size: 1rem;
  font-weight: 600;
}

/* The same columns in every group, so the groups line up. */
.grouped-table :deep(table) {
  table-layout: fixed;
  min-width: 760px;
}

.c-first {
  width: 22%;
}

.c-second {
  width: 13%;
}

.c-parts {
  width: 33%;
}

.c-built {
  width: 14%;
}

.c-action {
  width: 18%;
}

.empty {
  text-align: center;
  padding: 16px;
}

.kernel {
  color: var(--accent-blue);
}

/* Older kernels are still installable, but less in focus than the current one. */
.stale .kernel {
  color: var(--text-secondary);
}

.tag {
  margin-left: 8px;
  padding: 0 6px;
  font-size: 0.6875rem;
  color: var(--text-secondary);
  border: 1px solid var(--border-color);
  border-radius: 999px;
  vertical-align: middle;
  white-space: nowrap;
}

.tag.current {
  color: var(--accent-blue);
  border-color: rgba(var(--v-theme-primary), 0.5);
}

.parts {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}

.part {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 1px 8px;
  font-size: 0.75rem;
  color: var(--text-secondary);
  border: 1px solid var(--border-color);
  border-radius: 999px;
  white-space: nowrap;
  cursor: help;
}

a.part {
  cursor: pointer;
  text-decoration: none;
}

a.part:hover,
a.part:focus-visible {
  color: var(--accent-blue);
  border-color: rgba(var(--v-theme-primary), 0.5);
}

.part.absent {
  color: var(--text-muted);
  border-style: dashed;
}

.part.warn {
  color: var(--status-warning);
  border-color: var(--status-warning);
}

.part.building {
  color: var(--accent-blue);
  border-color: rgba(var(--v-theme-primary), 0.5);
}

.missing-row td {
  background: rgba(var(--v-theme-warning), 0.05);
}

.built {
  color: var(--text-secondary);
}

.actions {
  display: flex;
  gap: 6px;
  white-space: nowrap;
}
</style>
