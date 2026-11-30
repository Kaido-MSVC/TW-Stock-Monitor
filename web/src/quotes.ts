import type { Quote } from './types'

export type SortKey = 'code' | 'name' | 'close' | 'change' | 'percent' | 'volume' | 'value' | 'pe' | 'yield' | 'pb'
const collator = new Intl.Collator('zh-TW', { numeric: true })
const decimals = new Intl.NumberFormat('zh-TW', { maximumFractionDigits: 2 })

export function sortQuotes(quotes: Quote[], search: string, key: SortKey, desc: boolean, maxPE: number | null, minYield: number | null) {
  const term = search.trim().toLocaleUpperCase()
  return quotes.filter(q =>
    (q.code.includes(term) || q.name.toLocaleUpperCase().includes(term)) &&
    (maxPE == null || (q.pe != null && q.pe > 0 && q.pe <= maxPE)) &&
    (minYield == null || (q.yield != null && q.yield >= minYield)),
  ).sort((a, b) => {
    const x = a[key]
    const y = b[key]
    if (x == null || y == null) return Number(x == null) - Number(y == null)
    const compared = typeof x === 'number' && typeof y === 'number' ? x - y : collator.compare(String(x), String(y))
    return compared * (desc ? -1 : 1) || collator.compare(a.code, b.code)
  })
}

export function format(n: number | null | undefined, suffix = '') {
  return n == null ? '—' : decimals.format(n) + suffix
}
export function amount(n: number | null | undefined) {
  return n == null ? '—' : n >= 1e8 ? format(n / 1e8, ' 億') : format(n)
}
export function signed(n: number | null | undefined, suffix = '') {
  return (n != null && n > 0 ? '+' : '') + format(n, suffix)
}
export function direction(n: number | null | undefined) {
  return n == null || n === 0 ? '' : n > 0 ? 'up' : 'down'
}
