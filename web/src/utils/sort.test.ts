import { describe, expect, it } from 'vitest'
import { compareValues, nextSort, parseSort, sortRows } from './sort'

it('cycles a column through ascending, descending and the default order', () => {
  expect(nextSort(null, 'a')).toEqual({ key: 'a', dir: 'asc' })
  expect(nextSort({ key: 'a', dir: 'asc' }, 'a')).toEqual({ key: 'a', dir: 'desc' })
  expect(nextSort({ key: 'a', dir: 'desc' }, 'a')).toBeNull()
  expect(nextSort({ key: 'a', dir: 'desc' }, 'b')).toEqual({ key: 'b', dir: 'asc' })
})

it('compares numbers numerically and versions naturally', () => {
  expect(compareValues(9, 10)).toBeLessThan(0)
  expect(compareValues('7.2.9.arch1.1', '7.2.10.arch1.1')).toBeLessThan(0)
  expect(compareValues('2.4.10', '2.4.5')).toBeGreaterThan(0)
  expect(compareValues('zfs-linux', 'ZFS-LINUX')).toBe(0)
})

describe('sortRows', () => {
  const rows = [
    { n: 'b', v: 2 },
    { n: 'a', v: undefined },
    { n: 'c', v: 1 },
    { n: 'd', v: 2 },
  ]
  const columns = { n: (r: (typeof rows)[number]) => r.n, v: (r: (typeof rows)[number]) => r.v }
  const names = (s: Parameters<typeof sortRows>[1]) => sortRows(rows, s, columns).map((r) => r.n)

  it('keeps the default order without a sort', () => {
    expect(names(null)).toEqual(['b', 'a', 'c', 'd'])
  })

  it('sorts both ways, stable, with missing values last', () => {
    expect(names({ key: 'v', dir: 'asc' })).toEqual(['c', 'b', 'd', 'a'])
    expect(names({ key: 'v', dir: 'desc' })).toEqual(['b', 'd', 'c', 'a'])
    expect(names({ key: 'n', dir: 'desc' })).toEqual(['d', 'c', 'b', 'a'])
  })

  it('ignores an unknown column', () => {
    expect(names({ key: 'x', dir: 'asc' })).toEqual(['b', 'a', 'c', 'd'])
  })

  it('does not change its input', () => {
    sortRows(rows, { key: 'n', dir: 'asc' }, columns)
    expect(rows.map((r) => r.n)).toEqual(['b', 'a', 'c', 'd'])
  })
})

it('reads a stored sort and rejects anything else', () => {
  expect(parseSort('{"key":"size","dir":"desc"}', ['size'])).toEqual({ key: 'size', dir: 'desc' })
  expect(parseSort('{"key":"gone","dir":"desc"}', ['size'])).toBeNull()
  expect(parseSort('{"key":"size","dir":"up"}', ['size'])).toBeNull()
  expect(parseSort('not json', ['size'])).toBeNull()
  expect(parseSort(null, ['size'])).toBeNull()
})
