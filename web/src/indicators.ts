import { hasPrices, type Bar } from './analysis'

export const averagePeriods = [5, 10, 20, 60, 120, 240] as const
export const indicatorNames = {
  ema: 'EMA', macd: 'MACD', rsi: 'RSI', kd: 'KD', bollinger: '布林通道',
  atr: 'ATR', williams: 'Williams %R', obv: 'OBV',
} as const
export type Indicator = keyof typeof indicatorNames
export const defaultPeriods: Record<Indicator, number[]> = {
  ema: [20], macd: [12, 26, 9], rsi: [14], kd: [9, 3, 3],
  bollinger: [20, 2], atr: [14], williams: [14], obv: [],
}
export const parameterLabels: Record<Indicator, string[]> = {
  ema: ['週期'], macd: ['快線', '慢線', '訊號'], rsi: ['週期'],
  kd: ['回溯', 'K 平滑', 'D 平滑'], bollinger: ['週期', '標準差倍數'],
  atr: ['週期'], williams: ['週期'], obv: [],
}

type Samples = (number | undefined)[]
export interface IndicatorLine {
  label: string
  pane: 'price' | 'indicator'
  values: Map<string, number>
  histogram?: boolean
}

export function validPeriods(kind: Indicator, periods: number[]) {
  return periods.length === defaultPeriods[kind].length &&
    periods.every((n, i) => Number.isInteger(n) && n >= 1 && n <= (kind === 'bollinger' && i === 1 ? 10 : 240)) &&
    (kind !== 'macd' || periods[0] < periods[1])
}

function positive(value: number | null): number | undefined {
  return value != null && Number.isFinite(value) && value > 0 ? value : undefined
}

function rolling(values: Samples, period: number, summarize: (window: number[]) => number): Samples {
  let window: number[] = []
  return values.map(value => {
    if (value === undefined) {
      window = []
      return undefined
    }
    window.push(value)
    if (window.length > period) window.shift()
    return window.length === period ? summarize(window) : undefined
  })
}

const mean = (values: number[]) => values.reduce((sum, value) => sum + value, 0) / values.length

function smooth(values: Samples, period: number, weight: number): Samples {
  let length = 0
  let sum = 0
  let average = 0
  return values.map(value => {
    if (value === undefined) {
      length = 0
      sum = 0
      return undefined
    }
    if (length < period) {
      sum += value
      if (++length < period) return undefined
      average = sum / period
    } else average += weight * (value - average)
    return average
  })
}

function stochastic(bars: Bar[], period: number): Samples {
  let window: (Bar & { high: number; low: number })[] = []
  return bars.map(bar => {
    if (!hasPrices(bar)) {
      window = []
      return undefined
    }
    window.push(bar)
    if (window.length > period) window.shift()
    if (window.length < period) return undefined
    const high = Math.max(...window.map(b => b.high))
    const low = Math.min(...window.map(b => b.low))
    return high === low ? undefined : 100 * (bar.close - low) / (high - low)
  })
}

function relativeStrength(closes: Samples, period: number): Samples {
  const delta = closes.map((value, i) => {
    const previous = closes[i - 1]
    return value === undefined || previous === undefined ? undefined : value - previous
  })
  const gains = smooth(delta.map(v => v === undefined ? v : Math.max(v, 0)), period, 1 / period)
  const losses = smooth(delta.map(v => v === undefined ? v : Math.max(-v, 0)), period, 1 / period)
  return gains.map((gain, i) => {
    const loss = losses[i]
    if (gain === undefined || loss === undefined) return undefined
    return loss === 0 ? (gain === 0 ? 50 : 100) : 100 - 100 / (1 + gain / loss)
  })
}

function trueRanges(bars: Bar[]): Samples {
  return bars.map((bar, i) => {
    if (!hasPrices(bar)) return undefined
    const previous = i > 0 ? positive(bars[i - 1].close) : undefined
    return previous === undefined ? bar.high - bar.low
      : Math.max(bar.high - bar.low, Math.abs(bar.high - previous), Math.abs(bar.low - previous))
  })
}

function balanceVolume(bars: Bar[]): Samples {
  let total = 0
  let previous: number | undefined
  return bars.map(bar => {
    const close = positive(bar.close)
    if (close === undefined || bar.volume == null || !Number.isSafeInteger(bar.volume) || bar.volume < 0) {
      total = 0
      previous = undefined
      return undefined
    }
    if (previous !== undefined) total += Math.sign(close - previous) * bar.volume
    previous = close
    return total
  })
}

export function indicatorLines(bars: Bar[], averages: readonly number[], kind: Indicator | '', periods: number[]): IndicatorLine[] {
  const close = bars.map(bar => positive(bar.close))
  const make = (label: string, samples: Samples, pane: IndicatorLine['pane'] = 'indicator', histogram = false): IndicatorLine => {
    const values = new Map<string, number>()
    samples.forEach((v, i) => { if (v !== undefined) values.set(bars[i].date, v) })
    return { label, pane, values, histogram }
  }
  const lines = averages.map(period => make('MA' + period, rolling(close, period, mean), 'price'))
  if (!kind || !validPeriods(kind, periods)) return lines
  const [n, second, third] = periods
  const ema = (values: Samples, period: number) => smooth(values, period, 2 / (period + 1))
  switch (kind) {
    case 'ema': lines.push(make('EMA' + n, ema(close, n), 'price')); break
    case 'macd': {
      const slow = ema(close, second)
      const diff = ema(close, n).map((fast, i) => fast === undefined || slow[i] === undefined ? undefined : fast - slow[i]!)
      const signal = ema(diff, third)
      lines.push(make('DIF', diff), make('訊號', signal), make('柱狀值', diff.map((value, i) =>
        value === undefined || signal[i] === undefined ? undefined : value - signal[i]!), 'indicator', true))
      break
    }
    case 'rsi': lines.push(make('RSI', relativeStrength(close, n))); break
    case 'kd': {
      let k = 50
      let d = 50
      const kValues: Samples = []
      const dValues: Samples = []
      for (const rsv of stochastic(bars, n)) {
        if (rsv === undefined) {
          k = d = 50
          kValues.push(undefined)
          dValues.push(undefined)
          continue
        }
        k += (rsv - k) / second
        d += (k - d) / third
        kValues.push(k)
        dValues.push(d)
      }
      lines.push(make('K', kValues), make('D', dValues))
      break
    }
    case 'bollinger': {
      const middle = rolling(close, n, mean)
      const width = rolling(close, n, values => {
        const average = mean(values)
        return second * Math.sqrt(mean(values.map(value => (value - average) ** 2)))
      })
      lines.push(make('上軌', middle.map((v, i) => v === undefined ? v : v + width[i]!), 'price'),
        make('中軌', middle, 'price'),
        make('下軌', middle.map((v, i) => v === undefined ? v : v - width[i]!), 'price'))
      break
    }
    case 'atr': lines.push(make('ATR', smooth(trueRanges(bars), n, 1 / n))); break
    case 'williams': lines.push(make('Williams %R', stochastic(bars, n).map(value => value === undefined ? value : value - 100))); break
    case 'obv': lines.push(make('OBV', balanceVolume(bars))); break
  }
  return lines
}

export function performance(bars: Bar[]) {
  let high: number | undefined
  let low: number | undefined
  let peak: number | undefined
  let first: number | undefined
  let last: number | undefined
  let drawdown = 0
  let observations = 0
  for (const bar of bars) {
    if (hasPrices(bar)) {
      high = Math.max(high ?? bar.high, bar.high)
      low = Math.min(low ?? bar.low, bar.low)
    }
    const close = positive(bar.close)
    if (close === undefined) continue
    first ??= close
    last = close
    observations++
    peak = Math.max(peak ?? close, close)
    drawdown = Math.max(drawdown, (peak - close) / peak)
  }
  return { high, low, observations, return: observations < 2 ? undefined : 100 * (last! / first! - 1),
    drawdown: observations < 2 ? undefined : 100 * drawdown }
}

export function commonClosingDates(left: Bar[], right: Bar[]) {
  const rightDates = new Set(right.filter(bar => positive(bar.close) !== undefined).map(bar => bar.date))
  const shared = new Set(left.filter(bar => positive(bar.close) !== undefined && rightDates.has(bar.date)).map(bar => bar.date))
  return [left.filter(bar => shared.has(bar.date)), right.filter(bar => shared.has(bar.date))] as const
}
