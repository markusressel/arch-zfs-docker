// Pure helpers of the log viewer: line kinds for highlighting, collapsible sections and search.

/** How a log line is highlighted. */
export type LineKind = 'section' | 'step' | 'error' | 'warning' | 'meta' | 'plain'

const ERROR_RE = [
  /^==> ERROR/,
  /(^|[\s[(])(error|fatal)(:|\s*\[)/i, // "error: ...", "ERROR: ...", "fatal error: ...", not "perl-error"
  /make(\[\d+\])?: \*\*\*/,
  /\bFAILED\b/,
]
const WARNING_RE = [/^==> WARNING/, /(^|[\s[(])warning:/i]

/** Classifies a log line. makepkg and the build job print "==> " for a step and "  -> " for a sub-step. */
export function lineKind(line: string): LineKind {
  if (/^\[Stream .*\]$/.test(line) || line === 'Connecting to log stream...') return 'meta'
  if (ERROR_RE.some((re) => re.test(line))) return 'error'
  if (WARNING_RE.some((re) => re.test(line))) return 'warning'
  if (line.startsWith('==> ')) return 'section'
  if (/^\s+-> /.test(line)) return 'step'
  return 'plain'
}

/** A "==> " line that starts a collapsible section (not a "==> WARNING" or "==> ERROR" inside one). */
export const isSectionStart = (line: string) => line.startsWith('==> ') && !/^==> (WARNING|ERROR)/.test(line)

/** Indices of the section headers. A section runs until the next header or the end of the log. */
export function sectionStarts(lines: readonly string[]): number[] {
  const starts: number[] = []
  lines.forEach((line, i) => isSectionStart(line) && starts.push(i))
  return starts
}

/**
 * The headers whose section has content: a non-blank line before the next header. Only these can be folded; makepkg
 * prints many "==> " lines on their own ("==> Cleaning up..."), whose toggle would show nothing more.
 */
export function foldableSections(lines: readonly string[], starts: readonly number[]): Set<number> {
  const out = new Set<number>()
  starts.forEach((start, k) => {
    const end = k + 1 < starts.length ? starts[k + 1] : lines.length
    for (let i = start + 1; i < end; i++) {
      if (lines[i].trim()) {
        out.add(start)
        return
      }
    }
  })
  return out
}

/** The section header a line belongs to (itself for a header), or -1 before the first header. */
export function sectionOf(starts: readonly number[], line: number): number {
  let lo = 0
  let hi = starts.length - 1
  let found = -1
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    if (starts[mid] <= line) {
      found = starts[mid]
      lo = mid + 1
    } else hi = mid - 1
  }
  return found
}

/** Indices of the lines to show: the lines of collapsed sections are hidden, their headers stay. */
export function visibleLines(count: number, starts: readonly number[], collapsed: ReadonlySet<number>): number[] {
  const out: number[] = []
  let k = 0
  let hidden = false
  for (let i = 0; i < count; i++) {
    if (k < starts.length && starts[k] === i) {
      hidden = collapsed.has(i)
      k++
      out.push(i)
    } else if (!hidden) out.push(i)
  }
  return out
}

export interface SearchOptions {
  caseSensitive: boolean
  regex: boolean
}

/** [start, end) of each match in a line. */
export type Range = [number, number]

export interface Matcher {
  /** Set for an invalid regular expression; the matcher then finds nothing. */
  error?: string
  find(line: string): Range[]
}

const escapeRe = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/** Builds a matcher for the search box. An empty query finds nothing. */
export function makeMatcher(query: string, opts: SearchOptions): Matcher {
  if (!query) return { find: () => [] }
  let re: RegExp
  try {
    re = new RegExp(opts.regex ? query : escapeRe(query), opts.caseSensitive ? 'g' : 'gi')
  } catch (err) {
    return { error: err instanceof Error ? err.message : String(err), find: () => [] }
  }
  return {
    find(line) {
      const out: Range[] = []
      re.lastIndex = 0
      for (let m = re.exec(line); m; m = re.exec(line)) {
        if (m[0].length === 0) {
          // A pattern like "a*" matches empty strings: skip them instead of looping forever.
          re.lastIndex++
          continue
        }
        out.push([m.index, m.index + m[0].length])
      }
      return out
    },
  }
}

export interface Segment {
  text: string
  /** Index of the match within the line, or -1 for text between matches. */
  match: number
}

/** Splits a line into plain text and matches, for rendering the matches as <mark>. */
export function segments(line: string, ranges: readonly Range[]): Segment[] {
  if (ranges.length === 0) return [{ text: line, match: -1 }]
  const out: Segment[] = []
  let pos = 0
  ranges.forEach(([start, end], i) => {
    if (start > pos) out.push({ text: line.slice(pos, start), match: -1 })
    out.push({ text: line.slice(start, end), match: i })
    pos = end
  })
  if (pos < line.length) out.push({ text: line.slice(pos), match: -1 })
  return out
}

/** One search hit: the line and the index of the match within it. */
export interface Hit {
  line: number
  match: number
}

/** All hits of the log in order, and the ranges per matching line. */
export function search(lines: readonly string[], matcher: Matcher): { hits: Hit[]; ranges: Map<number, Range[]> } {
  const hits: Hit[] = []
  const ranges = new Map<number, Range[]>()
  lines.forEach((line, i) => {
    const r = matcher.find(line)
    if (r.length === 0) return
    ranges.set(i, r)
    r.forEach((_, m) => hits.push({ line: i, match: m }))
  })
  return { hits, ranges }
}

/** The log as one text, as downloaded or copied. */
export const logText = (lines: readonly string[]) => (lines.length ? lines.join('\n') + '\n' : '')

/** File name of a downloaded log, e.g. "zfs-build-1796382258-8b803e.log". */
export const logFileName = (jobName: string) => `${jobName.replace(/[^A-Za-z0-9._-]/g, '_')}.log`
