// Pure helpers of the bar charts: axis ticks and their labels.

/** Steps of a count axis: 1, 2, 5, 10, 20, 50, ... */
const COUNT_STEPS = [1, 2, 5, 10, 20, 25, 50, 100, 200, 250, 500, 1000, 2000, 5000, 10000]
/** Steps of a duration axis in seconds: round minutes and hours. */
const DURATION_STEPS = [15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400]

/**
 * Ticks from 0 up to the first tick at or above `max`, with the smallest step that needs at most `maxTicks` intervals.
 * The last tick is the top of the scale.
 */
export function niceTicks(max: number, kind: 'count' | 'duration', maxTicks = 4): number[] {
  const steps = kind === 'count' ? COUNT_STEPS : DURATION_STEPS
  const top = Math.max(max, kind === 'count' ? 1 : steps[0])
  const step = steps.find((s) => Math.ceil(top / s) <= maxTicks) ?? Math.ceil(top / maxTicks)
  const ticks: number[] = []
  for (let v = 0; v < top; v += step) ticks.push(v)
  ticks.push(ticks[ticks.length - 1] + step)
  return ticks
}

/** A duration tick as "0", "30s", "2m", "1h 30m". */
export function formatDurationTick(sec: number): string {
  if (sec === 0) return '0'
  const h = Math.floor(sec / 3600)
  const m = Math.floor((sec % 3600) / 60)
  const s = sec % 60
  const parts = [h && `${h}h`, m && `${m}m`, s && `${s}s`].filter(Boolean)
  return parts.join(' ')
}

/**
 * Labels for the x axis of a time series of bars: the date of a bar where the date changes, at least `minGap` bars
 * after the previous label, so the labels do not collide. The first bar always gets one.
 */
export function dateLabels(dates: ReadonlyArray<string | undefined>, minGap: number, format: (d: Date) => string): Map<number, string> {
  const out = new Map<number, string>()
  let lastIndex = -Infinity
  let lastText = ''
  dates.forEach((iso, i) => {
    if (!iso) return
    const text = format(new Date(iso))
    if (text === lastText || i - lastIndex < minGap) return
    out.set(i, text)
    lastIndex = i
    lastText = text
  })
  return out
}

/** "Dec 4" in the browser's locale. */
export const shortDate = (d: Date) => d.toLocaleDateString(undefined, { month: 'short', day: 'numeric' })
