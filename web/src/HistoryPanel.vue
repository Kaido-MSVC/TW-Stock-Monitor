<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import MarketChart from './MarketChart.vue'
import { mutate, request } from './api'
import { aggregate, hasPrices, isPartialPeriod, monthsBefore, taipeiDay, withAverages } from './analysis'
import type { AnalysisResult, DateRange, Interval } from './analysis'
import type { Average } from './types'
import { t } from './strings'

const props = defineProps<{ code: string; dark: boolean; snapshot: string }>()
const emit = defineEmits<{ refreshed: [] }>()
const index = computed(() => props.code === 'TAIEX')
const first = computed(() => index.value ? '1999-01-05' : '2010-01-04')
const today = ref(taipeiDay())
const presets = [{ months: 1, label: '一個月' }, { months: 3, label: '三個月' },
  { months: 6, label: '六個月' }, { months: 12, label: '一年' }]
const intervals: Record<Interval, string> = { day: '日 K', week: '週 K', month: '月 K' }
const interval = ref<Interval>('day')
const preset = ref<number | 'all' | 'custom'>(3)
const from = ref(monthsBefore(today.value, 3))
const to = ref(today.value)
const range = ref({ start: from.value, end: to.value })
const result = ref<AnalysisResult>()
const displayedRange = ref<DateRange>(range.value)
const busy = ref(false)
const feedback = ref('')
const problem = ref('')
const sourceStatus = ref<Pick<AnalysisResult, 'offline' | 'warning'>>()
const csvInput = ref<HTMLInputElement>()
const averageKeys: Average[] = ['ma5', 'ma10', 'ma20']
const averages = ref([...averageKeys])
const activeAverages = computed(() => interval.value === 'day' ? averages.value : undefined)
const points = computed(() => {
  const bars = aggregate(result.value?.bars ?? [], interval.value)
  if (interval.value === 'day') return index.value ? bars : withAverages(bars)
  return bars.map(bar => ({
    ...bar,
    partialPeriod: isPartialPeriod(bar.date, interval.value, displayedRange.value, today.value),
  }))
})
const complete = computed(() => points.value.filter(hasPrices).length)
const missing = computed(() => (result.value?.bars ?? []).filter(bar => !hasPrices(bar)).length)
let current: AbortController | undefined

function showTime(value: string) {
  return new Intl.DateTimeFormat('zh-TW', { timeZone: 'Asia/Taipei', dateStyle: 'short', timeStyle: 'short', hourCycle: 'h23' })
    .format(new Date(value))
}
function path() {
  return '/analysis/' + encodeURIComponent(props.code)
}
function query() {
  return '?' + new URLSearchParams(range.value).toString()
}
async function run(work: (signal: AbortSignal) => Promise<void>) {
  current?.abort()
  const controller = new AbortController()
  current = controller
  busy.value = true
  problem.value = ''
  feedback.value = ''
  try { await work(controller.signal) }
  catch (error) {
    if (!controller.signal.aborted) {
      problem.value = error instanceof Error && error.message !== 'Failed to fetch'
        ? error.message : '無法連線到本機服務。'
    }
  } finally {
    if (current === controller) {
      current = undefined
      busy.value = false
    }
  }
}
async function read(signal: AbortSignal) {
  const requested = range.value
  const data = await request<AnalysisResult>(path() + query(), signal)
  if (!signal.aborted) {
    result.value = data
    displayedRange.value = requested
  }
}
function setRange(choice: typeof preset.value) {
  today.value = taipeiDay()
  preset.value = choice
  if (choice === 'custom') return
  from.value = choice === 'all' ? first.value : monthsBefore(today.value, choice)
  to.value = today.value
  range.value = { start: from.value, end: to.value }
  void run(read)
}
function searchRange() {
  today.value = taipeiDay()
  if (!from.value || !to.value || from.value < first.value || to.value > today.value || from.value > to.value) {
    problem.value = '請選擇有效的起訖日期。'
    return
  }
  range.value = { start: from.value, end: to.value }
  void run(read)
}
function refresh() {
  void run(async signal => {
    today.value = taipeiDay()
    const requested = range.value
    const data = await mutate<AnalysisResult>(path() + '/refresh' + query(), 'POST', {}, signal)
    if (signal.aborted) return
    result.value = data
    displayedRange.value = requested
    sourceStatus.value = data
    if (!data.warning) {
      feedback.value = '已更新盤後行情。'
      if (!index.value) emit('refreshed')
    }
  })
}
function cancel() {
  current?.abort()
  feedback.value = '已取消等待。已儲存的資料仍可查詢。'
}
async function decodeCSV(file: File) {
  if (file.size > 128 * 1024) throw new Error('單一 CSV 不可超過 128 KB。')
  const bytes = await file.arrayBuffer()
  try { return new TextDecoder('utf-8', { fatal: true }).decode(bytes) }
  catch { return new TextDecoder('big5', { fatal: true }).decode(bytes) }
}
function importCSV(event: Event) {
  const input = event.target as HTMLInputElement
  const files = [...(input.files ?? [])]
  input.value = ''
  if (!files.length) return
  void run(async signal => {
    let records = 0
    try {
      for (const file of files) {
        const csv = await decodeCSV(file)
        if (signal.aborted) return
        try { records += await mutate<number>(path() + '/import', 'POST', { csv }, signal) }
        catch (error) {
          throw new Error(file.name + '：' + (error instanceof Error ? error.message : '匯入失敗。'), { cause: error })
        }
      }
    } finally {
      if (records > 0 && !signal.aborted) {
        feedback.value = '已匯入 ' + records + ' 筆。圖表依目前指定區間顯示。'
        await read(signal)
      }
    }
  })
}
function clear() {
  if (!window.confirm('清除這個標的的 CSV 匯入資料與指數歷史快取？原有的每日盤後行情與自選股會保留。')) return
  void run(async signal => {
    await mutate(path() + '/clear', 'POST', { confirm: true }, signal)
    if (signal.aborted) return
    await read(signal)
    feedback.value = '已清除這個標的的額外歷史快取。'
  })
}
function toggleAverage(key: Average) {
  averages.value = averages.value.includes(key) ? averages.value.filter(value => value !== key) : [...averages.value, key]
}

watch(() => props.snapshot, () => { if (!busy.value) void run(read) })
watch(() => props.code, () => {
  result.value = undefined
  sourceStatus.value = undefined
  interval.value = 'day'
  setRange(preset.value === 'custom' ? 3 : preset.value)
}, { immediate: true })
onBeforeUnmount(() => current?.abort())
</script>

<template>
  <section class="panel chart-panel history-panel" :aria-busy="busy">
    <div class="section-head chart-head">
      <h2>{{ index ? '加權指數 K 線' : '歷史行情' }}</h2>
      <div class="chart-options" role="group" aria-label="K 線週期">
        <button v-for="(label, key) in intervals" :key="key" type="button" class="button"
          :aria-pressed="interval === key" @click="interval = key">{{ label }}</button>
      </div>
    </div>
    <div class="history-controls">
      <div class="chart-options">
        <label class="history-filter">日期區間
          <select :value="preset" aria-label="歷史期間" :disabled="busy"
            @change="setRange(($event.target as HTMLSelectElement).value === 'all' ? 'all' : ($event.target as HTMLSelectElement).value === 'custom' ? 'custom' : Number(($event.target as HTMLSelectElement).value))">
            <option v-for="p in presets" :key="p.months" :value="p.months">{{ p.label }}</option>
            <option value="all">全部本機</option>
            <option value="custom">自訂</option>
          </select>
        </label>
        <button class="button" :disabled="busy" type="button" @click="refresh">重新整理</button>
        <button v-if="busy" class="button" type="button" @click="cancel">取消</button>
      </div>
      <div v-if="!index && interval === 'day'" class="chart-options" role="group" aria-label="移動平均線">
        <button v-for="key in averageKeys" :key="key" class="button ma" :class="key" :aria-pressed="averages.includes(key)"
          type="button" @click="toggleAverage(key)">{{ key.toUpperCase() }}</button>
      </div>
    </div>
    <form v-if="preset === 'custom'" class="history-controls history-dates" @submit.prevent="searchRange">
      <label class="history-filter">起日 <input v-model="from" type="date" :min="first" :max="to || today" required></label>
      <label class="history-filter">迄日 <input v-model="to" type="date" :min="from || first" :max="today" required></label>
      <button class="button" type="submit" :disabled="busy">查詢</button>
    </form>

    <div v-if="busy || problem || feedback || sourceStatus?.warning" class="history-status">
      <p v-if="busy" role="status">{{ points.length ? '處理中，保留目前圖表。' : '正在讀取歷史行情…' }}</p>
      <p v-if="problem" class="history-error" role="alert">{{ problem }}</p>
      <p v-if="sourceStatus?.warning" role="status"><strong v-if="sourceStatus.offline">離線／來源異常 · </strong>{{ sourceStatus.warning }}</p>
      <p v-if="feedback" role="status">{{ feedback }}</p>
    </div>
    <MarketChart v-if="points.length" :bars="points" :dark="dark" :index="index" :averages="activeAverages" />
    <p v-else-if="!busy" class="empty">這段期間沒有本機行情。可重新整理近期盤後資料，或匯入指定月份的 CSV。</p>
    <div class="history-meta">
      <span v-if="result?.bars.length">交易日期 <b>{{ result.bars[0].date }} ～ {{ result.bars.at(-1)?.date }}</b></span>
      <span v-else>查詢區間 <b>{{ range.start }} ～ {{ range.end }}</b></span>
      <span v-if="result?.snapshotUpdated">盤後快照 <time :datetime="result.snapshotUpdated">{{ showTime(result.snapshotUpdated) }}</time></span>
      <span v-if="index && result?.indexUpdated">指數下載 <time :datetime="result.indexUpdated">{{ showTime(result.indexUpdated) }}</time></span>
      <span v-if="result?.imported">CSV 匯入 <time :datetime="result.imported">{{ showTime(result.imported) }}</time></span>
    </div>
    <p class="chart-note">{{ t.source }} · {{ index ? '加權價格指數 · 成交量為全市場成交股數' : t.rawPrice + '（未調整除權息）' }}
      <template v-if="points.length"> · {{ complete }} 根 K 線</template><template v-if="missing"> · {{ missing }} 日缺完整 OHLC</template>
    </p>
    <p v-if="interval !== 'day' && points.length" class="chart-note">
      {{ interval === 'week' ? '週 K 以週一至週日分組' : '月 K 依曆月分組' }}，只彙整查詢區間內的有效行情。
      「未完整週期」表示查詢區間只涵蓋週期的一部分，或週期尚未結束。
    </p>
    <details class="history-import">
      <summary>匯入官方 CSV 與管理快取</summary>
      <p>在證交所查詢頁手動下載所需月份的 CSV，依資料適用條款使用。可一次選擇多個月份，程式只在本機匯入。</p>
      <div class="chart-options">
        <template v-if="index">
          <a href="https://www.twse.com.tw/zh/indices/taiex/mi-5min-hist.html" target="_blank" rel="noopener noreferrer">指數 OHLC</a>
          <a href="https://www.twse.com.tw/zh/trading/historical/fmtqik.html" target="_blank" rel="noopener noreferrer">市場成交量</a>
        </template>
        <a v-else href="https://www.twse.com.tw/zh/trading/historical/stock-day.html" target="_blank" rel="noopener noreferrer">個股日成交資訊</a>
        <button class="button" type="button" :disabled="busy" @click="csvInput?.click()">選擇 CSV</button>
        <input ref="csvInput" type="file" accept=".csv,text/csv" multiple hidden @change="importCSV">
        <button class="button danger" type="button" :disabled="busy || !result?.hasExtra" @click="clear">清除歷史快取</button>
      </div>
    </details>
  </section>
</template>
