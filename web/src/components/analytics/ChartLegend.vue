<script setup lang="ts">
// The legend of a chart, as in Grafana: clicking an entry shows only that series, clicking it again shows all.
// An entry with `hidden` is switched off on its own (a reference line), the others stay.
export interface LegendItem {
  key: string
  label: string
  swatch: 'ok' | 'fail' | 'median'
  /** The series is the only one shown. */
  isolated?: boolean
  /** The series is switched off. */
  hidden?: boolean
  hint?: string
}

const props = defineProps<{ items: LegendItem[] }>()
const emit = defineEmits<{ toggle: [key: string] }>()

const anyIsolated = () => props.items.some((i) => i.isolated)
</script>

<template>
  <div class="legend" role="group" aria-label="Legend: click an entry to filter">
    <button
      v-for="i in items"
      :key="i.key"
      type="button"
      class="entry"
      :class="{ off: i.hidden || (anyIsolated() && !i.isolated && i.swatch !== 'median'), isolated: i.isolated }"
      :aria-pressed="i.isolated || (i.swatch === 'median' && !i.hidden)"
      :title="i.hint"
      @click="emit('toggle', i.key)"
    >
      <i :class="i.swatch" />{{ i.label }}
    </button>
  </div>
</template>

<style scoped>
.legend {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 8px;
  margin-top: 12px;
  font-size: 0.75rem;
}

.entry {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  font: inherit;
  color: var(--text-secondary);
  background: none;
  border: 1px solid transparent;
  border-radius: 999px;
  cursor: pointer;
}

.entry:hover,
.entry:focus-visible {
  color: var(--text-primary);
  border-color: var(--border-color);
}

.entry.isolated {
  color: var(--text-primary);
  border-color: var(--border-color);
}

.entry.off {
  opacity: 0.45;
  text-decoration: line-through;
}

i {
  display: inline-block;
  width: 10px;
  height: 10px;
  margin-right: 6px;
  border-radius: 2px;
}

.ok {
  background: var(--accent-blue);
}

.fail {
  background: var(--status-error);
}

.median {
  height: 0;
  border-top: 1px dashed var(--text-muted);
  border-radius: 0;
}
</style>
