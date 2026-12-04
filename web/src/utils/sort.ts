// Sorting of table rows by a column. No sort state means the default order of the table.

export type SortDir = 'asc' | 'desc'

export interface SortState {
  key: string
  dir: SortDir
}

/** The value of a row in a sortable column. Missing values sort last in both directions. */
export type SortValue = string | number | undefined | null

/** A click on a column header: ascending, then descending, then back to the default order. */
export function nextSort(state: SortState | null, key: string): SortState | null {
  if (state?.key !== key) return { key, dir: 'asc' }
  return state.dir === 'asc' ? { key, dir: 'desc' } : null
}

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })

/** Compares two values: numbers numerically, text naturally ("7.2.9" before "7.2.10"). */
export function compareValues(a: SortValue, b: SortValue): number {
  if (typeof a === 'number' && typeof b === 'number') return a - b
  return collator.compare(String(a), String(b))
}

const missing = (v: SortValue) => v === undefined || v === null || v === ''

/** Sorts rows by a column (stable, missing values last); without a state the rows keep their order. */
export function sortRows<T>(rows: readonly T[], state: SortState | null, columns: Record<string, (row: T) => SortValue>): T[] {
  const value = state && columns[state.key]
  if (!state || !value) return [...rows]
  const sign = state.dir === 'asc' ? 1 : -1
  return rows
    .map((row, i) => ({ row, i, v: value(row) }))
    .sort((a, b) => {
      const ma = missing(a.v)
      const mb = missing(b.v)
      if (ma || mb) return ma === mb ? a.i - b.i : ma ? 1 : -1
      return sign * compareValues(a.v, b.v) || a.i - b.i
    })
    .map((x) => x.row)
}

/** Reads a stored sort state; anything unexpected counts as the default order. */
export function parseSort(raw: string | null, keys: readonly string[]): SortState | null {
  if (!raw) return null
  try {
    const s = JSON.parse(raw) as Partial<SortState>
    return typeof s.key === 'string' && keys.includes(s.key) && (s.dir === 'asc' || s.dir === 'desc') ? { key: s.key, dir: s.dir } : null
  } catch {
    return null
  }
}
