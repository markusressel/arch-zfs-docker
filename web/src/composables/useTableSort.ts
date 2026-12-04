import { computed, ref, watch, type Ref } from 'vue'
import { nextSort, parseSort, sortRows, type SortState, type SortValue } from '../utils/sort'

/**
 * Column sorting of a table. `table` names the table: its sort is kept in this browser, like the
 * theme. `columns` maps each sortable column to the value its rows are sorted by.
 */
export function useTableSort<T>(table: string, rows: Ref<readonly T[]>, columns: Record<string, (row: T) => SortValue>) {
  const storageKey = `sort:${table}`
  const keys = Object.keys(columns)

  function stored(): SortState | null {
    try {
      return parseSort(localStorage.getItem(storageKey), keys)
    } catch {
      return null
    }
  }

  const sort = ref<SortState | null>(stored())
  watch(sort, (s) => {
    try {
      if (s) localStorage.setItem(storageKey, JSON.stringify(s))
      else localStorage.removeItem(storageKey)
    } catch {
      // Storage unavailable: the sort lasts until the page is reloaded.
    }
  })

  return {
    sort,
    sorted: computed(() => sortRows(rows.value, sort.value, columns)),
    /** Next state of a column: ascending, descending, default order. */
    toggle: (key: string) => (sort.value = nextSort(sort.value, key)),
    reset: () => (sort.value = null),
    isDefault: computed(() => sort.value === null),
  }
}
