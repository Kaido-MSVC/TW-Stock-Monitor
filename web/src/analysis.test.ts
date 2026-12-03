import test from 'node:test'
import assert from 'node:assert/strict'
import { aggregate, hasPrices, isPartialPeriod, monthsBefore, taipeiDay, withAverages } from './analysis'
import type { Bar } from './analysis'

const bar = (date: string, open: number, high: number, low: number, close: number, volume: number): Bar =>
  ({ date, open, high, low, close, volume })

test('daily, Monday-based weekly and calendar-month aggregates preserve real dates and OHLCV', () => {
  const thu = bar('2026-04-30', 10, 14, 9, 12, 100)
  const fri = bar('2026-05-01', 12, 15, 11, 13, 200)
  const mon = bar('2026-05-04', 13, 14, 8, 9, 300)
  const unsorted = [mon, fri, thu]
  assert.deepEqual(aggregate(unsorted, 'day'), [thu, fri, mon])
  assert.deepEqual(aggregate(unsorted, 'week'), [bar(thu.date, 10, 15, 9, 13, 300), mon])
  assert.deepEqual(aggregate(unsorted, 'month'), [thu, bar(fri.date, 12, 15, 8, 9, 500)])
  assert.deepEqual(unsorted, [mon, fri, thu])
})

test('partial sessions preserve volume, omit invalid candles and leave unknown volume unset', () => {
  const missing = { date: '2026-12-01', open: null, high: null, low: null, close: null, volume: 0 }
  const valid = bar('2026-12-02', 10, 14, 9, 12, 500)
  const closeOnly = { ...missing, date: '2026-12-03', close: 15, volume: null }
  assert.equal(hasPrices(aggregate([missing], 'day')[0]), false)
  assert.deepEqual(aggregate([closeOnly, valid, missing], 'week'), [{ ...valid, date: missing.date, volume: null }])
  assert.equal(aggregate([closeOnly], 'day')[0].close, 15)
  assert.equal(aggregate([missing, valid], 'month')[0].volume, 500)
  assert.equal(aggregate([{ ...missing, volume: Number.MAX_SAFE_INTEGER }, valid], 'month')[0].volume, null)
})

test('Taipei dates and calendar month presets handle date boundaries', () => {
  assert.equal(taipeiDay(new Date('2026-12-02T16:00:00Z')), '2026-12-03')
  assert.equal(monthsBefore('2024-03-31', 1), '2024-02-29')
  assert.equal(monthsBefore('2026-03-31', 1), '2026-02-28')
  assert.equal(monthsBefore('2026-03-31', 6), '2025-09-30')
})

test('partial markers distinguish date-range boundaries and open calendar periods', () => {
  const range = { start: '2026-11-02', end: '2026-11-30' }
  assert.equal(isPartialPeriod('2026-11-02', 'week', range, '2026-12-04'), false)
  assert.equal(isPartialPeriod('2026-11-30', 'week', range, '2026-12-08'), true)
  assert.equal(isPartialPeriod('2026-11-02', 'month', range, '2026-12-04'), true)
  assert.equal(isPartialPeriod('2026-11-02', 'month', { ...range, start: '2026-11-01' }, '2026-12-04'), false)
  assert.equal(isPartialPeriod('2026-12-01', 'week', { ...range, end: '2026-12-06' }, '2026-12-04'), true)
  assert.equal(isPartialPeriod('2026-12-01', 'month', { ...range, end: '2026-12-31' }, '2026-12-04'), true)
  assert.equal(isPartialPeriod('2026-11-02', 'day', range, '2026-11-02'), false)
})

test('existing daily averages use valid closes, with no value for a suspended session', () => {
  const bars = [1, 2, 3, 4, 5].map(n => bar('2026-12-0' + n, n, n, n, n, 1))
  const points = withAverages([...bars, { ...bars[4], date: '2026-12-06', close: null }])
  assert.equal(points[3].ma5, undefined)
  assert.equal(points[4].ma5, 3)
  assert.equal(points[5].ma5, undefined)
  assert.equal(points[4].ma10, undefined)
})
