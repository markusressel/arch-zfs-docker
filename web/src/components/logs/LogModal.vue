<script setup lang="ts">
import {
  mdiCheck,
  mdiChevronDown,
  mdiChevronUp,
  mdiContentCopy,
  mdiDownload,
  mdiFormatLetterCase,
  mdiMagnify,
  mdiRegex,
  mdiUnfoldLessHorizontal,
  mdiUnfoldMoreHorizontal,
} from '@mdi/js'
import { computed, onBeforeUnmount, onMounted, ref, toRef, watch } from 'vue'
import { useBuilds } from '../../composables/useBuilds'
import { useClipboard } from '../../composables/useClipboard'
import { useLogStream } from '../../composables/useLogStream'
import { foldableSections, logFileName, logText, makeMatcher, search, sectionOf, sectionStarts } from '../../utils/logView'
import AppButton from '../ui/AppButton.vue'
import AppModal from '../ui/AppModal.vue'
import LogJobDetails from './LogJobDetails.vue'
import LogTerminal from './LogTerminal.vue'

const props = defineProps<{ jobName: string }>()
const emit = defineEmits<{ close: [] }>()

const { lines } = useLogStream(toRef(props, 'jobName'))
const { builds } = useBuilds()
const job = computed(() => builds.value.find((j) => j.name === props.jobName))

const terminal = ref<InstanceType<typeof LogTerminal> | null>(null)
const showJump = computed(() => terminal.value?.following === false)

// Sections and folding
const starts = computed(() => sectionStarts(lines.value))
const foldable = computed(() => foldableSections(lines.value, starts.value))
const collapsed = ref<Set<number>>(new Set())
function toggle(start: number) {
  const next = new Set(collapsed.value)
  if (!next.delete(start)) next.add(start)
  collapsed.value = next
}
const collapseAll = () => (collapsed.value = new Set(foldable.value))
const expandAll = () => (collapsed.value = new Set())

// Search
const query = ref('')
const caseSensitive = ref(false)
const regex = ref(false)
const searchField = ref<{ focus: () => void } | null>(null)
const matcher = computed(() => makeMatcher(query.value, { caseSensitive: caseSensitive.value, regex: regex.value }))
const result = computed(() => search(lines.value, matcher.value))
const hitIndex = ref(0)
const current = computed(() => result.value.hits[hitIndex.value])
const counter = computed(() => {
  if (!query.value || matcher.value.error) return ''
  const n = result.value.hits.length
  return n ? `${hitIndex.value + 1}/${n}` : 'No results'
})

/** Shows a hit: expands its section if needed and scrolls it into view. */
function reveal() {
  const hit = current.value
  if (!hit) return
  const section = sectionOf(starts.value, hit.line)
  if (section !== hit.line && collapsed.value.has(section)) toggle(section)
  void terminal.value?.scrollToLine(hit.line)
}

function step(delta: number) {
  const n = result.value.hits.length
  if (!n) return
  hitIndex.value = (hitIndex.value + delta + n) % n
  reveal()
}

// A new query starts at the first hit; new log lines keep the current one.
watch([query, caseSensitive, regex], () => {
  hitIndex.value = 0
  reveal()
})

function find(text: string) {
  regex.value = false
  query.value = text
}

// Ctrl+F (Cmd+F) searches the log instead of the page while the dialog is open.
function onKey(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'f') {
    e.preventDefault()
    searchField.value?.focus()
  }
}
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))

// Copy and download take the whole log buffer, including collapsed sections.
const { copied, copy } = useClipboard()
function download() {
  const url = URL.createObjectURL(new Blob([logText(lines.value)], { type: 'text/plain' }))
  const a = document.createElement('a')
  a.href = url
  a.download = logFileName(props.jobName)
  a.click()
  URL.revokeObjectURL(url)
}
</script>

<template>
  <AppModal dark max-width="1200px" @close="emit('close')">
    <template #header>
      <strong class="title">Build log</strong>
      <v-spacer />
      <AppButton v-if="showJump" size="small" @click="terminal?.scrollToBottom()">Jump to Bottom &darr;</AppButton>
      <AppButton size="small" @click="emit('close')">Close</AppButton>
    </template>

    <LogJobDetails :job-name="jobName" :job="job" class="mb-3" @find="find" />

    <div class="toolbar">
      <v-text-field
        ref="searchField"
        v-model="query"
        :prepend-inner-icon="mdiMagnify"
        placeholder="Search the log (Ctrl+F)"
        density="compact"
        hide-details
        clearable
        class="search"
        :error="!!matcher.error"
        @keydown.enter.exact.prevent="step(1)"
        @keydown.shift.enter.prevent="step(-1)"
      />
      <v-btn
        :icon="mdiFormatLetterCase"
        size="small"
        :variant="caseSensitive ? 'tonal' : 'text'"
        :color="caseSensitive ? 'primary' : undefined"
        :aria-pressed="caseSensitive"
        title="Match case"
        aria-label="Match case"
        @click="caseSensitive = !caseSensitive"
      />
      <v-btn
        :icon="mdiRegex"
        size="small"
        :variant="regex ? 'tonal' : 'text'"
        :color="regex ? 'primary' : undefined"
        :aria-pressed="regex"
        title="Regular expression"
        aria-label="Regular expression"
        @click="regex = !regex"
      />
      <span class="counter" :class="{ error: matcher.error }" :title="matcher.error">{{ matcher.error ? 'Invalid regex' : counter }}</span>
      <v-btn :icon="mdiChevronUp" size="small" variant="text" :disabled="!result.hits.length" title="Previous match (Shift+Enter)" aria-label="Previous match" @click="step(-1)" />
      <v-btn :icon="mdiChevronDown" size="small" variant="text" :disabled="!result.hits.length" title="Next match (Enter)" aria-label="Next match" @click="step(1)" />
      <v-spacer />
      <v-btn :icon="mdiUnfoldLessHorizontal" size="small" variant="text" :disabled="!foldable.size" title="Collapse all sections" aria-label="Collapse all sections" @click="collapseAll" />
      <v-btn :icon="mdiUnfoldMoreHorizontal" size="small" variant="text" :disabled="!collapsed.size" title="Expand all sections" aria-label="Expand all sections" @click="expandAll" />
      <v-btn :icon="copied ? mdiCheck : mdiContentCopy" size="small" variant="text" title="Copy the log" aria-label="Copy the log" @click="copy(logText(lines))" />
      <v-btn :icon="mdiDownload" size="small" variant="text" title="Download the log" aria-label="Download the log" @click="download" />
    </div>

    <LogTerminal ref="terminal" :lines="lines" :starts="starts" :foldable="foldable" :collapsed="collapsed" :ranges="result.ranges" :current="current" @toggle="toggle" />
  </AppModal>
</template>

<style scoped>
.title {
  font-size: 1rem;
}

.toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 8px;
}

.search {
  flex: 0 1 360px;
  min-width: 200px;
}

.counter {
  min-width: 8ch;
  font-size: 0.75rem;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}

.counter.error {
  color: rgb(var(--v-theme-error));
}
</style>
