<script setup lang="ts">
import { mdiArrowDown, mdiArrowUp, mdiSwapVertical } from '@mdi/js'
import { computed } from 'vue'
import type { SortState } from '../../utils/sort'

/** A table header cell that sorts by its column on click (ascending, descending, default order). */
const props = defineProps<{ label: string; column: string; sort: SortState | null }>()
const emit = defineEmits<{ toggle: [column: string] }>()

const dir = computed(() => (props.sort?.key === props.column ? props.sort.dir : null))
const ariaSort = computed(() => (dir.value === 'asc' ? 'ascending' : dir.value === 'desc' ? 'descending' : 'none'))
const hint = computed(() =>
  dir.value === 'asc' ? `Sorted by ${props.label}, ascending. Click for descending.` : dir.value === 'desc' ? `Sorted by ${props.label}, descending. Click for the default order.` : `Sort by ${props.label}`,
)
</script>

<template>
  <th :aria-sort="ariaSort">
    <button type="button" class="sort" :class="{ active: dir }" :title="hint" @click="emit('toggle', column)">
      {{ label }}
      <v-icon :icon="dir === 'asc' ? mdiArrowUp : dir === 'desc' ? mdiArrowDown : mdiSwapVertical" size="14" class="icon" />
    </button>
  </th>
</template>

<style scoped>
.sort {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-transform: inherit;
  letter-spacing: inherit;
  cursor: pointer;
}

.icon {
  opacity: 0;
  transition: opacity 0.15s;
}

.sort:hover .icon,
.sort:focus-visible .icon,
.active .icon {
  opacity: 1;
}

.active {
  color: rgb(var(--v-theme-primary));
}
</style>
