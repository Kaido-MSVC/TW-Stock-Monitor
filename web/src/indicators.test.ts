import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Bar } from './analysis'
import { commonClosingDates, indicatorLines, performance, validPeriods } from './indicators'

function bars(closes: (number | null)[]): Bar[] {
  const start = Date.UTC(2025, 0, 1)
  return closes.map((close, i) => ({
    date: new Date(start + 86400000 * i).toISOString().slice(0, 10),
    open: close, high: close == null ? null : close + 2,
    low: close == null ? null : close - 2, close, volume: (i + 1) * 100,
  }))
}

function near(actual: number | undefined, expected: number) {
  assert.ok(actual != null && Math.abs(actual - expected) < 1e-9, `expected ${expected}, got ${actual}`)
}

test('SMA long windows and indicator initialization honor the available trading days', () => {
  const input = bars(Array.from({ length: 240 }, (_, i) => i + 10))
  const lines = indicatorLines(input, [60, 120, 240], '', [])
  assert.deepEqual(lines.map(line => line.values.size), [181, 121, 1])
  assert.deepEqual(lines.map(line => line.values.get(input[239].date)), [219.5, 189.5, 129.5])
  const broken = bars([10, 12, null, 14, 16, 20])
  const [ema] = indicatorLines(broken, [], 'ema', [2])
  assert.deepEqual([...ema.values.values()], [11, 15, 55 / 3])
  assert.equal(ema.values.get(broken[3].date), undefined)
})

test('MACD signal and histogram use independent EMA warm-up windows', () => {
  const input = bars([10, 20, 30, 40, 60])
  const [diff, signal, histogram] = indicatorLines(input, [], 'macd', [2, 3, 2])
  assert.equal(diff.values.get(input[2].date), 5)
  assert.equal(signal.values.get(input[2].date), undefined)
  assert.equal(signal.values.get(input[3].date), 5)
  near(diff.values.get(input[4].date), 20 / 3)
  near(signal.values.get(input[4].date), 55 / 9)
  near(histogram.values.get(input[4].date), 5 / 9)
  assert.ok(histogram.histogram)
  assert.equal(validPeriods('macd', [26, 12, 9]), false)
  assert.equal(validPeriods('rsi', [0]), false)
})

test('RSI and ATR use Wilder averages; KD starts from 50 and Williams spans −100 to 0', () => {
  const input = bars([10, 12, 11, 15])
  const [rsi] = indicatorLines(input, [], 'rsi', [2])
  near(rsi.values.get(input[2].date), 200 / 3)
  near(rsi.values.get(input[3].date), 1000 / 11)
  assert.equal(rsi.values.get(input[1].date), undefined)
  assert.deepEqual([...indicatorLines(bars([10, 10, 10]), [], 'rsi', [2])[0].values.values()], [50])
  assert.deepEqual([...indicatorLines(input, [], 'atr', [2])[0].values.values()], [4, 4, 5])
  const [k, d] = indicatorLines(input, [], 'kd', [2, 3, 3])
  near(k.values.get(input[1].date), 500 / 9)
  near(d.values.get(input[1].date), 1400 / 27)
  const [williams] = indicatorLines(input, [], 'williams', [2])
  near(williams.values.get(input[1].date), -100 / 3)
  const flat = bars([10, 10]).map(bar => ({ ...bar, high: bar.close, low: bar.close }))
  assert.equal(indicatorLines(flat, [], 'williams', [2])[0].values.size, 0)
})

test('Bollinger bands use population deviation, OBV uses signed volume, and gaps stay absent', () => {
  const input = bars([10, 14, 12, 12, null, 16])
  const [upper, middle, lower] = indicatorLines(input, [], 'bollinger', [2, 2])
  assert.deepEqual([upper, middle, lower].map(line => line.values.get(input[1].date)), [16, 12, 8])
  assert.deepEqual([...indicatorLines(input, [], 'obv', [])[0].values.values()], [0, 200, -100, -100, 0])
})

test('range performance uses intraday extremes, closing drawdown, and aligned comparison dates', () => {
  const input = bars([10, 20, 12, 14])
  const stats = performance(input)
  near(stats.return, 40)
  assert.deepEqual([stats.high, stats.low, stats.drawdown], [22, 8, 40])
  const [left, right] = commonClosingDates(input, bars([null, 100, null, 120]))
  assert.deepEqual(left.map(row => row.date), right.map(row => row.date))
  near(performance(left).return, -30)
  near(performance(right).return, 20)
  assert.equal(performance(input.slice(0, 1)).return, undefined)
})
