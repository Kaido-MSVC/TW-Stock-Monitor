export interface Quote {
  exchange?: 'otc'
  code: string
  name: string
  date: string
  open: number | null
  high: number | null
  low: number | null
  close: number | null
  change: number | null
  percent: number | null
  volume: number | null
  value: number | null
  trades: number | null
  pe: number | null
  pb: number | null
  yield: number | null
  ma5?: number
  ma10?: number
  ma20?: number
}
export interface Market {
  date: string
  index: number
  change: number | null
  percent: number | null
  value: number | null
  volume: number | null
  trades: number | null
}
export interface Dashboard {
  date: string
  downloaded: string
  ratioDate: string
  otc?: { date: string; downloaded: string; ratioDate: string }
  update?: { downloaded: string; warning?: string }
  quotes: Quote[]
  markets: Market[]
  watchlist: string[]
}
export interface Settings {
  theme: 'system' | 'light' | 'dark'
  auto: boolean
}
export type Average = 'ma5' | 'ma10' | 'ma20'
