export interface Bar {
  date: string
  open: number | null
  high: number | null
  low: number | null
  close: number | null
  volume: number | null
}

export interface AnalysisResult {
  bars: Bar[]
  snapshotUpdated: string
  indexUpdated: string
  imported: string
  hasExtra: boolean
  offline: boolean
  warning?: string
}
export type Interval = 'day' | 'week' | 'month'
export interface DateRange {
  start: string
  end: string
}

export function hasPrices(bar: Bar): bar is Bar & { open: number; high: number; low: number; close: number } {
  const { open, high, low, close } = bar
  return open != null && high != null && low != null && close != null &&
    low > 0 && low <= Math.min(open, close) && high >= Math.max(open, close)
}

function bucket(date: string, interval: Interval) {
  if (interval === 'day') return date
  if (interval === 'month') return date.slice(0, 7)
  const monday = new Date(date + 'T00:00:00Z')
  monday.setUTCDate(monday.getUTCDate() - (monday.getUTCDay() + 6) % 7)
  return monday.toISOString().slice(0, 10)
}

export function isPartialPeriod(date: string, interval: Interval, range: DateRange, today: string) {
  if (interval === 'day') return false
  const start = interval === 'week' ? bucket(date, interval) : date.slice(0, 7) + '-01'
  const endDate = new Date(start + 'T00:00:00Z')
  if (interval === 'week') endDate.setUTCDate(endDate.getUTCDate() + 6)
  else endDate.setUTCMonth(endDate.getUTCMonth() + 1, 0)
  const end = endDate.toISOString().slice(0, 10)
  return range.start > start || range.end < end || today <= end
}

export function aggregate(bars: Bar[], interval: Interval): Bar[] {
  const byDate = new Map(bars.map(bar => [bar.date, bar]))
  const groups = new Map<string, Bar>()
  for (const date of [...byDate.keys()].sort()) {
    const bar = byDate.get(date)!
    const key = bucket(date, interval)
    const previous = groups.get(key)
    if (!previous) {
      groups.set(key, hasPrices(bar) ? { ...bar } : { ...bar, open: null, high: null, low: null })
      continue
    }
    if (previous.volume != null && bar.volume != null) {
      const total = previous.volume + bar.volume
      previous.volume = Number.isSafeInteger(total) ? total : null
    } else previous.volume = null
    if (!hasPrices(bar)) continue
    previous.open ??= bar.open
    previous.high = Math.max(previous.high ?? bar.high, bar.high)
    previous.low = Math.min(previous.low ?? bar.low, bar.low)
    previous.close = bar.close
  }
  return [...groups.values()]
}

export function taipeiDay(now = new Date()) {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Asia/Taipei', year: 'numeric', month: '2-digit', day: '2-digit',
  }).formatToParts(now)
  const value = (type: Intl.DateTimeFormatPartTypes) => parts.find(p => p.type === type)?.value
  return [value('year'), value('month'), value('day')].join('-')
}

export function monthsBefore(day: string, months: number) {
  const original = new Date(day + 'T00:00:00Z')
  const first = new Date(Date.UTC(original.getUTCFullYear(), original.getUTCMonth() - months, 1))
  const lastDay = new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth() + 1, 0)).getUTCDate()
  first.setUTCDate(Math.min(original.getUTCDate(), lastDay))
  return first.toISOString().slice(0, 10)
}

export function withAverages(bars: Bar[]) {
  const closes: number[] = []
  return bars.map(bar => {
    if (bar.close != null && bar.close > 0) {
      closes.push(bar.close)
      if (closes.length > 20) closes.shift()
    }
    const ma = (n: number) => bar.close != null && bar.close > 0 && closes.length >= n
      ? closes.slice(-n).reduce((sum, close) => sum + close, 0) / n : undefined
    return { ...bar, ma5: ma(5), ma10: ma(10), ma20: ma(20) }
  })
}
