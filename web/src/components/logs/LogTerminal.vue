<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useStickToBottom } from '../../composables/useStickToBottom'
import { lineKind, segments, visibleLines, type Hit, type LineKind, type Range } from '../../utils/logView'

const props = defineProps<{
  lines: string[]
  /** Indices of the section headers (sectionStarts). */
  starts: number[]
  /** Headers of the sections with content (foldableSections); only these get a toggle. */
  foldable: ReadonlySet<number>
  /** Headers of the collapsed sections. */
  collapsed: ReadonlySet<number>
  /** Search matches per line. */
  ranges: ReadonlyMap<number, Range[]>
  /** The search hit to emphasize, if any. */
  current?: Hit
}>()
const emit = defineEmits<{ toggle: [start: number] }>()

const el = ref<HTMLElement | null>(null)
const { following, onScroll, scrollToBottom, contentChanged } = useStickToBottom(el)

// Only new lines are classified while the buffer grows; a new or trimmed buffer starts over.
let kindCache: LineKind[] = []
let kindSource: string[] = []
const kinds = computed(() => {
  const lines = props.lines
  const reuse = kindSource.length > 0 && kindSource.length <= lines.length && lines[0] === kindSource[0] ? kindSource.length : 0
  const out = kindCache.slice(0, reuse)
  for (let i = reuse; i < lines.length; i++) out.push(lineKind(lines[i]))
  kindCache = out
  kindSource = lines
  return out
})

const visible = computed(() => visibleLines(props.lines.length, props.starts, props.collapsed))
const gutterWidth = computed(() => `${String(props.lines.length).length + 1}ch`)

const isCurrent = (line: number, match: number) => props.current?.line === line && props.current.match === match

// Runs after the DOM was updated: stay pinned to the bottom only while the user is following.
// onScroll afterwards: folding can make the content fit, which counts as being at the bottom.
watch(
  visible,
  () => {
    contentChanged()
    onScroll()
  },
  { flush: 'post' },
)

/** Scrolls a line into the middle of the view (it must be visible, i.e. not in a collapsed section). */
async function scrollToLine(line: number) {
  await nextTick()
  const box = el.value
  const row = box?.querySelector<HTMLElement>(`[data-line="${line}"]`)
  if (!box || !row) return
  box.scrollTop = row.offsetTop - box.clientHeight / 2
  onScroll()
}

defineExpose({ following, scrollToBottom, scrollToLine })
</script>

<template>
  <div ref="el" class="terminal" :style="{ '--gutter': gutterWidth }" @scroll.passive="onScroll">
    <div v-for="i in visible" :key="i" class="row" :class="kinds[i]" :data-line="i">
      <span class="num">{{ i + 1 }}</span>
      <button
        v-if="foldable.has(i)"
        type="button"
        class="fold"
        :aria-expanded="!collapsed.has(i)"
        :title="collapsed.has(i) ? 'Expand section' : 'Collapse section'"
        @click="emit('toggle', i)"
      >
        {{ collapsed.has(i) ? '▸' : '▾' }}
      </button>
      <span v-else class="fold" />
      <span class="text"
        ><template v-for="(seg, k) in segments(lines[i], ranges.get(i) ?? [])" :key="k"
          ><mark v-if="seg.match >= 0" class="hit" :class="{ current: isCurrent(i, seg.match) }">{{ seg.text }}</mark
          ><template v-else>{{ seg.text }}</template></template
        ><span v-if="foldable.has(i) && collapsed.has(i)" class="folded"> …</span></span
      >
    </div>
  </div>
</template>

<style scoped>
.terminal {
  position: relative;
  height: 55vh;
  min-height: 300px;
  overflow: auto;
  padding: 8px 0;
  font-family: var(--font-mono);
  font-size: 0.8125rem;
  line-height: 1.5;
  color: #e6edf3;
  background: #0d1117;
  border-radius: 6px;
}

.row {
  display: grid;
  grid-template-columns: calc(var(--gutter) + 8px) 1.5em 1fr;
  padding-right: 12px;
}

.row:hover {
  background: rgba(255, 255, 255, 0.04);
}

.num {
  padding-right: 8px;
  white-space: nowrap;
  text-align: right;
  color: #6e7681;
  user-select: none;
}

.fold {
  padding: 0;
  border: 0;
  background: none;
  color: #8b949e;
  font: inherit;
  cursor: pointer;
  user-select: none;
}

.text {
  white-space: pre-wrap;
  word-break: break-all;
}

.section .text {
  color: #79c0ff;
  font-weight: 600;
}

.step .text {
  color: #a5d6ff;
}

.warning .text {
  color: #e3b341;
}

.error {
  background: rgba(248, 81, 73, 0.12);
}

.error .text {
  color: #ff7b72;
}

.meta .text {
  color: #8b949e;
  font-style: italic;
}

.hit {
  background: rgba(227, 179, 65, 0.35);
  color: inherit;
  border-radius: 2px;
}

.hit.current {
  background: #e3b341;
  color: #0d1117;
}

.folded {
  color: #8b949e;
}
</style>
