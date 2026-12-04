import { describe, expect, it } from 'vitest'
import type { JobSummary } from '../types/api'
import { bucketOf, computeAnalytics, filterFromQuery, filterToQuery, durationBuckets, durationDelta, filterRuns, insights, variantHealth } from './analytics'

const job = (name: string, status: JobSummary['status'], durationSec: number, endTime?: string, extra: Partial<JobSummary> = {}): JobSummary => ({
  name,
  namespace: 'ns',
  status,
  durationSec,
  variant: '',
  endTime,
  ...extra,
})
const lts = (name: string, status: JobSummary['status'], durationSec: number) => job(name, status, durationSec, undefined, { variant: 'lts' })

// newest first, like the API
const builds = [
  job('c', 'Failed', 30),
  job('b', 'Succeeded', 600, '2026-01-02T00:00:00Z'),
  job('a', 'Succeeded', 1200, '2026-01-01T00:00:00Z'),
  job('run', 'Running', 5),
]

describe('computeAnalytics', () => {
  it('summarises finished jobs only', () => {
    const a = computeAnalytics(builds)
    expect(a.finishedCount).toBe(3)
    expect(a.successRate).toBe(67)
    expect(a.medianBuildSec).toBe(900)
    expect(a.medianSample).toEqual({ count: 2, minSec: 600, maxSec: 1200, skipped: 0, thresholdSec: 120 })
    expect(a.lastSuccessAt).toBe('2026-01-02T00:00:00Z')
    expect(a.finished.map((b) => b.name)).toEqual(['a', 'b', 'c'])
    expect(a.failedCount).toBe(1)
    expect(a.lastSuccess?.name).toBe('b')
  })

  it('leaves successful builds that compiled nothing out of the median', () => {
    const a = computeAnalytics([job('quick', 'Succeeded', 40), ...builds])
    expect(a.medianBuildSec).toBe(900)
    expect(a.medianSample).toMatchObject({ count: 2, skipped: 1 })
  })

  it('counts failures that never got to run', () => {
    const a = computeAnalytics([job('x', 'Failed', 0), ...builds])
    expect(a.failedCount).toBe(2)
    expect(a.successRate).toBe(50)
  })

  it('leaves out maintenance tasks', () => {
    const a = computeAnalytics([job('rm', 'Failed', 5), ...builds].map((b) => (b.name === 'rm' ? { ...b, task: 'remove-package' } : b)))
    expect(a.finishedCount).toBe(3)
    expect(a.finished.map((b) => b.name)).not.toContain('rm')
  })

  it('handles empty input', () => {
    const a = computeAnalytics([])
    expect(a.successRate).toBeNull()
    expect(a.medianBuildSec).toBe(0)
    expect(a.recent).toMatchObject({ count: 0, successRate: null })
    expect(a.failingNow).toEqual([])
    expect(a.trends).toEqual({ successRate: [], failuresPerWeek: [], buildSec: [] })
  })

  it('tells the last 30 days apart from the history', () => {
    const now = Date.UTC(2026, 11, 4)
    const daysAgo = (d: number) => new Date(now - d * 86_400_000).toISOString()
    // 20 failures 60 to 41 days ago, then 10 successes in the last 10 days; newest first
    const history = [
      ...Array.from({ length: 20 }, (_, i) => job(`f${i}`, 'Failed', 300, daysAgo(60 - i))),
      ...Array.from({ length: 10 }, (_, i) => job(`s${i}`, 'Succeeded', 300, daysAgo(10 - i))),
    ].reverse()
    const a = computeAnalytics(history, now)
    expect(a.successRate).toBe(33)
    expect(a.recent).toEqual({ days: 30, count: 10, failed: 0, successRate: 100 })
    expect(a.failedCount).toBe(20)
    expect(a.lastFailureAt).toBe(daysAgo(41))
    expect(a.since).toBe(daysAgo(60))
    // the rate climbs back once the failures leave the 30 days
    expect(a.trends.successRate.slice(0, 20)).toEqual(Array(20).fill(0))
    expect(a.trends.successRate[29]).toBe(100)
    // 9 weeks from the first build to now; the failures fall into the first three
    expect(a.trends.failuresPerWeek).toHaveLength(9)
    expect(a.trends.failuresPerWeek.reduce((x, y) => x + y)).toBe(20)
    expect(a.trends.failuresPerWeek.slice(3)).toEqual([0, 0, 0, 0, 0, 0])
    expect(a.trends.buildSec).toEqual(Array(10).fill(300))
  })

  it('names the kernels whose latest build failed', () => {
    const a = computeAnalytics([lts('l2', 'Failed', 30), job('s', 'Succeeded', 600, '2026-01-03T00:00:00Z'), lts('l1', 'Succeeded', 600)])
    expect(a.failingNow).toEqual(['linux-lts'])
  })
})

describe('durationBuckets', () => {
  it('counts jobs per bucket', () => {
    const counts = Object.fromEntries(durationBuckets(computeAnalytics(builds).finished).map((b) => [b.label, b.count]))
    expect(counts['<1m']).toBe(1)
    expect(counts['5-15m']).toBe(1)
    expect(counts['15-30m']).toBe(1)
  })

  it('splits each bucket into succeeded and failed builds', () => {
    for (const b of durationBuckets(computeAnalytics(builds).finished)) expect(b.succeeded + b.failed).toBe(b.count)
  })
})

describe('durationBuckets', () => {
  it('skips jobs without a duration', () => {
    expect(durationBuckets([job('x', 'Failed', 0)]).every((b) => b.count === 0)).toBe(true)
  })

  it('maps a duration to its bucket', () => {
    expect(bucketOf(30)).toBe('<1m')
    expect(bucketOf(300)).toBe('5-15m')
    expect(bucketOf(7200)).toBe('>1h')
  })
})

describe('filterRuns', () => {
  const runs = [job('a', 'Succeeded', 600), lts('b', 'Failed', 30), lts('c', 'Succeeded', 1200)]
  const names = (f: Parameters<typeof filterRuns>[1]) => filterRuns(runs, f).map((r) => r.name)

  it('filters by variant, status and duration bucket', () => {
    expect(names({})).toEqual(['a', 'b', 'c'])
    expect(names({ variant: 'lts' })).toEqual(['b', 'c'])
    expect(names({ variant: '' })).toEqual(['a'])
    expect(names({ status: 'Failed' })).toEqual(['b'])
    expect(names({ variant: 'lts', bucket: '15-30m' })).toEqual(['c'])
  })
})

describe('variantHealth', () => {
  it('reports a failing streak since the last success', () => {
    // newest first
    const h = variantHealth([lts('f2', 'Failed', 40), job('std', 'Succeeded', 600), lts('f1', 'Failed', 50), lts('ok', 'Succeeded', 900), lts('old', 'Failed', 10)], 'lts')
    expect(h.state).toBe('failing')
    expect(h.failStreak).toBe(2)
    expect(h.lastRun?.name).toBe('f2')
    expect(h.lastFailure?.name).toBe('f2')
    expect(h.lastSuccess?.name).toBe('ok')
    expect(h.runs).toBe(4)
    expect(h.successRate).toBe(25)
    expect(h.recent.map((r) => r.name)).toEqual(['old', 'ok', 'f1', 'f2'])
  })

  it('is healthy after a success and building while a job runs', () => {
    expect(variantHealth([job('ok', 'Succeeded', 600), job('f', 'Failed', 40)], '').state).toBe('healthy')
    const h = variantHealth([job('run', 'Running', 5), job('f', 'Failed', 40)], '')
    expect(h.state).toBe('building')
    expect(h.active?.name).toBe('run')
  })

  it('is idle without builds and ignores maintenance tasks', () => {
    const h = variantHealth([job('rm', 'Failed', 5, undefined, { task: 'remove-package' })], '')
    expect(h.state).toBe('idle')
    expect(h.successRate).toBeNull()
  })
})

describe('durationDelta', () => {
  it('compares a real successful build with the median', () => {
    expect(durationDelta(job('a', 'Succeeded', 900), 600)).toBe(50)
    expect(durationDelta(job('a', 'Succeeded', 300), 600)).toBe(-50)
  })

  it('is null when there is nothing to compare', () => {
    expect(durationDelta(job('a', 'Failed', 900), 600)).toBeNull()
    expect(durationDelta(job('a', 'Succeeded', 30), 600)).toBeNull()
    expect(durationDelta(job('a', 'Succeeded', 900), 0)).toBeNull()
  })
})

describe('insights', () => {
  it('flags failing variants first, with the newest failure', () => {
    const list = insights([job('run', 'Running', 5), lts('f2', 'Failed', 40), lts('f1', 'Failed', 50), lts('ok', 'Succeeded', 900)])
    expect(list.map((i) => i.kind)).toEqual(['failing', 'building'])
    const failing = list[0]!
    expect(failing.kind === 'failing' && failing.count).toBe(2)
    expect(failing.variant).toBe('lts')
    expect(failing.job.name).toBe('f2')
  })

  it('flags a build that took much longer than usual', () => {
    const list = insights([job('slow', 'Succeeded', 1800), job('a', 'Succeeded', 600), job('b', 'Succeeded', 660), job('c', 'Succeeded', 540)])
    expect(list).toHaveLength(1)
    expect(list[0]).toMatchObject({ kind: 'slow', variant: '', percent: 186, medianSec: 630 })
    expect(list[0]!.job.name).toBe('slow')
  })

  it('needs enough history to call a build slow', () => {
    expect(insights([job('slow', 'Succeeded', 1800), job('a', 'Succeeded', 600)])).toEqual([])
  })

  it('only looks at the requested variants', () => {
    expect(insights([lts('f', 'Failed', 40)], [''])).toEqual([])
  })
})

describe('filter query', () => {
  it('round trips through the URL', () => {
    for (const f of [{}, { variant: '' }, { variant: 'lts', status: 'Failed' as const, bucket: '5-15m' }]) {
      expect(filterFromQuery(filterToQuery(f))).toEqual(f)
    }
  })

  it('ignores unknown values', () => {
    expect(filterFromQuery({ variant: ['lts'], status: 'Running', bucket: 'nope' })).toEqual({})
  })
})
