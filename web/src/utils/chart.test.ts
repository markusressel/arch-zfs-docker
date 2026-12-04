import { describe, expect, it } from 'vitest'
import { dateLabels, formatDurationTick, niceTicks } from './chart'

describe('niceTicks', () => {
  it('covers the maximum with round counts', () => {
    expect(niceTicks(77, 'count')).toEqual([0, 20, 40, 60, 80])
    expect(niceTicks(3, 'count')).toEqual([0, 1, 2, 3])
    expect(niceTicks(0, 'count')).toEqual([0, 1])
    expect(niceTicks(100, 'count')).toEqual([0, 25, 50, 75, 100])
  })

  it('covers the maximum with round durations', () => {
    expect(niceTicks(370, 'duration')).toEqual([0, 120, 240, 360, 480])
    expect(niceTicks(189, 'duration')).toEqual([0, 60, 120, 180, 240])
    expect(niceTicks(20, 'duration')).toEqual([0, 15, 30])
    expect(niceTicks(5400, 'duration')).toEqual([0, 1800, 3600, 5400])
  })
})

it('formats duration ticks', () => {
  expect(formatDurationTick(0)).toBe('0')
  expect(formatDurationTick(30)).toBe('30s')
  expect(formatDurationTick(120)).toBe('2m')
  expect(formatDurationTick(5400)).toBe('1h 30m')
})

it('labels the dates where they change, apart enough not to collide', () => {
  const day = (d: number) => `2026-12-0${d}T10:00:00Z`
  const dates = [day(1), day(1), day(2), day(3), day(3), day(3), day(3), day(4), undefined, day(5)]
  const labels = dateLabels(dates, 3, (d) => String(d.getUTCDate()))
  expect([...labels]).toEqual([
    [0, '1'],
    [3, '3'],
    [7, '4'],
  ])
})
