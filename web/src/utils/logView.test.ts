import { describe, expect, it } from 'vitest'
import { foldableSections, lineKind, logFileName, logText, makeMatcher, search, sectionOf, sectionStarts, segments, visibleLines } from './logView'

describe('lineKind', () => {
  it('classifies the lines of a build log', () => {
    expect(lineKind('==> Building zfs-utils from AUR...')).toBe('section')
    expect(lineKind('  -> Downloading zfs-2.4.5.tar.gz...')).toBe('step')
    expect(lineKind('error: failed to commit transaction (conflicting files)')).toBe('error')
    expect(lineKind('==> ERROR: A failure occurred in build().')).toBe('error')
    expect(lineKind('make[2]: *** [Makefile:123: all] Error 1')).toBe('error')
    expect(lineKind('/tmp/x.c:3:1: fatal error: linux/foo.h: No such file')).toBe('error')
    expect(lineKind('==> WARNING: Possibly missing firmware for module: amdgpu')).toBe('warning')
    expect(lineKind('warning: base-devel-1-2 is up to date -- skipping')).toBe('warning')
    expect(lineKind('[Stream ended]')).toBe('meta')
    expect(lineKind('checking for gcc... gcc')).toBe('plain')
  })

  it('does not take package names for errors', () => {
    expect(lineKind('installing perl-error...')).toBe('plain')
    expect(lineKind('extra/perl-error  0.17031-1')).toBe('plain')
  })
})

describe('sections', () => {
  const lines = ['intro', '==> A', 'a1', '==> WARNING: w', 'a2', '==> B', 'b1', 'b2']

  it('starts a section at each "==> " line but not at warnings and errors', () => {
    expect(sectionStarts(lines)).toEqual([1, 5])
  })

  it('folds only sections with content', () => {
    const log = ['==> Making package', 'make', '==> Initcpio image generation successful', '==> Blank', '   ', '==> Last']
    expect(foldableSections(log, sectionStarts(log))).toEqual(new Set([0]))
    expect(foldableSections(lines, sectionStarts(lines))).toEqual(new Set([1, 5]))
  })

  it('finds the section of a line', () => {
    const starts = sectionStarts(lines)
    expect(sectionOf(starts, 0)).toBe(-1)
    expect(sectionOf(starts, 1)).toBe(1)
    expect(sectionOf(starts, 4)).toBe(1)
    expect(sectionOf(starts, 7)).toBe(5)
  })

  it('hides the lines of collapsed sections but keeps their headers', () => {
    const starts = sectionStarts(lines)
    expect(visibleLines(lines.length, starts, new Set())).toEqual([0, 1, 2, 3, 4, 5, 6, 7])
    expect(visibleLines(lines.length, starts, new Set([1]))).toEqual([0, 1, 5, 6, 7])
    expect(visibleLines(lines.length, starts, new Set([1, 5]))).toEqual([0, 1, 5])
  })
})

describe('makeMatcher', () => {
  it('finds plain text case-insensitively by default', () => {
    const m = makeMatcher('err', { caseSensitive: false, regex: false })
    expect(m.find('Error and error')).toEqual([
      [0, 3],
      [10, 13],
    ])
  })

  it('respects case sensitivity', () => {
    expect(makeMatcher('Err', { caseSensitive: true, regex: false }).find('Error error')).toEqual([[0, 3]])
  })

  it('treats regex characters literally unless regex is on', () => {
    expect(makeMatcher('a.c', { caseSensitive: false, regex: false }).find('abc a.c')).toEqual([[4, 7]])
    expect(makeMatcher('a.c', { caseSensitive: false, regex: true }).find('abc a.c')).toEqual([
      [0, 3],
      [4, 7],
    ])
  })

  it('reports an invalid regex and finds nothing', () => {
    const m = makeMatcher('(', { caseSensitive: false, regex: true })
    expect(m.error).toBeTruthy()
    expect(m.find('(')).toEqual([])
  })

  it('skips empty matches', () => {
    expect(makeMatcher('x*', { caseSensitive: false, regex: true }).find('axxb')).toEqual([[1, 3]])
  })

  it('finds nothing for an empty query', () => {
    expect(makeMatcher('', { caseSensitive: false, regex: false }).find('abc')).toEqual([])
  })
})

it('splits a line into text and matches', () => {
  expect(
    segments('a err b err', [
      [2, 5],
      [8, 11],
    ]),
  ).toEqual([
    { text: 'a ', match: -1 },
    { text: 'err', match: 0 },
    { text: ' b ', match: -1 },
    { text: 'err', match: 1 },
  ])
  expect(segments('plain', [])).toEqual([{ text: 'plain', match: -1 }])
})

it('lists every hit in order', () => {
  const { hits, ranges } = search(['x', 'a a', 'b', 'a'], makeMatcher('a', { caseSensitive: false, regex: false }))
  expect(hits).toEqual([
    { line: 1, match: 0 },
    { line: 1, match: 1 },
    { line: 3, match: 0 },
  ])
  expect([...ranges.keys()]).toEqual([1, 3])
})

it('builds the download text and file name', () => {
  expect(logText(['a', 'b'])).toBe('a\nb\n')
  expect(logText([])).toBe('')
  expect(logFileName('zfs-build-1-ab')).toBe('zfs-build-1-ab.log')
  expect(logFileName('a/b c')).toBe('a_b_c.log')
})
