<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { CandlestickSeries, ColorType, createChart, CrosshairMode, HistogramSeries, LineSeries } from 'lightweight-charts'
import type { IChartApi, ISeriesApi, MouseEventParams } from 'lightweight-charts'
import type { Average, Market } from './types'
import { hasPrices } from './analysis'
import type { Bar } from './analysis'
import { format } from './quotes'
import { t } from './strings'

type ChartBar = Bar & Partial<Record<Average, number | undefined>> & { partialPeriod?: boolean }
const props = defineProps<{ bars?: ChartBar[]; markets?: Market[]; dark: boolean; averages?: Average[]; index?: boolean }>()
const averageKeys: Average[] = ['ma5', 'ma10', 'ma20']
const averageColors = { ma5: '#bb7b18', ma10: '#6780e2', ma20: '#9c61ce' }
const host = ref<HTMLElement>()
const cursor = ref('')
const byDate = computed(() => new Map((props.bars ?? []).map(bar => [bar.date, bar])))
const focus = computed(() => byDate.value.get(cursor.value) ?? props.bars?.at(-1))
const candleCount = computed(() => (props.bars ?? []).filter(hasPrices).length)
const hasVolume = computed(() => props.bars?.some(b => b.volume != null) ?? false)

let chart: IChartApi | undefined
let candleSeries: ISeriesApi<'Candlestick'> | undefined
let volume: ISeriesApi<'Histogram'> | undefined
let line: ISeriesApi<'Line'>
let resizeFrame = 0
const averageSeries = new Map<Average, ISeriesApi<'Line'>>()

function crosshair({ time }: MouseEventParams) {
  if (typeof time === 'string') cursor.value = time
  else if (typeof time === 'object') cursor.value = [time.year, String(time.month).padStart(2, '0'), String(time.day).padStart(2, '0')].join('-')
  else cursor.value = ''
}

function color(bar: Bar) {
  if (!hasPrices(bar) || bar.close === bar.open) return '#838ba2'
  return bar.close > bar.open ? '#d14a53' : '#16966e'
}

function theme() {
  const dark = props.dark
  const grid = dark ? '#293649' : '#e9edf4'
  const edge = dark ? '#39475e' : '#d7deea'
  chart?.applyOptions({
    layout: {
      background: { type: ColorType.Solid, color: dark ? '#192433' : '#ffffff' },
      textColor: dark ? '#becbe1' : '#4f5e78',
      panes: { separatorColor: edge, separatorHoverColor: grid },
    },
    grid: { vertLines: { color: grid }, horzLines: { color: grid } },
    rightPriceScale: { borderColor: edge },
    timeScale: { borderColor: edge },
  })
  line.applyOptions({ color: dark ? '#9baeff' : '#4054c6' })
}

function toggleAverages() {
  for (const [key, line] of averageSeries) line.applyOptions({ visible: props.averages?.includes(key) ?? false })
}

function paint() {
  if (!chart) return
  cursor.value = ''
  const points = props.bars ?? []
  const showLine = Boolean(props.markets || props.index && candleCount.value === 0)
  line.applyOptions({ visible: showLine })
  line.setData(showLine ? (props.markets ?? points.map(b => ({ date: b.date, index: b.close })))
    .map(m => m.index == null ? { time: m.date } : { time: m.date, value: m.index }) : [])
  candleSeries?.setData(points.map(b => hasPrices(b) ? {
    time: b.date, open: b.open, high: b.high, low: b.low, close: b.close, color: color(b), wickColor: color(b),
  } : { time: b.date }))

  if (hasVolume.value && !volume) {
    volume = chart.addSeries(HistogramSeries, { priceFormat: { type: 'volume' }, priceLineVisible: false }, 1)
    chart.panes()[1]?.setStretchFactor(0.27)
  } else if (!hasVolume.value && volume) {
    chart.removeSeries(volume)
    volume = undefined
  }
  volume?.setData(points.map(b => b.volume == null ? { time: b.date } : { time: b.date, value: b.volume, color: color(b) }))
  for (const [key, line] of averageSeries) {
    line.setData(points.map(b => b[key] == null ? { time: b.date } : { time: b.date, value: b[key] }))
  }
  fit()
}

function fit() {
  const count = props.markets?.length ?? props.bars?.length ?? 0
  if (!chart || !count) return
  const scale = chart.timeScale()
  // 留出兩側半根以上的空間，避免首尾 K 棒被繪圖區裁切。
  const margin = !props.markets && count < 5 ? Math.max(1, (scale.width() / 48 - count) / 2) : 1
  scale.setVisibleLogicalRange({ from: -margin, to: count - 1 + margin })
}

function fitOnResize() {
  cancelAnimationFrame(resizeFrame)
  resizeFrame = requestAnimationFrame(fit)
}

onMounted(() => {
  if (!host.value) return
  chart = createChart(host.value, {
    autoSize: true,
    crosshair: { mode: CrosshairMode.Normal },
    layout: { attributionLogo: true },
    timeScale: { lockVisibleTimeRangeOnResize: true },
    localization: { locale: 'zh-TW' },
  })
  line = chart.addSeries(LineSeries, { lineWidth: 2 })
  if (props.bars) {
    candleSeries = chart.addSeries(CandlestickSeries, { borderVisible: false })
    if (!props.index) {
      for (const key of averageKeys) {
        averageSeries.set(key, chart.addSeries(LineSeries, {
          color: averageColors[key], lineWidth: 1, priceLineVisible: false, lastValueVisible: false,
        }))
      }
    }
  }
  theme()
  paint()
  toggleAverages()
  chart.subscribeCrosshairMove(crosshair)
  chart.timeScale().subscribeSizeChange(fitOnResize)
})
watch(() => [props.bars, props.markets], paint, { flush: 'post' })
watch(() => props.dark, () => { if (chart) theme() })
watch(() => props.averages, toggleAverages)
onBeforeUnmount(() => {
  chart?.timeScale().unsubscribeSizeChange(fitOnResize)
  cancelAnimationFrame(resizeFrame)
  chart?.remove()
})
</script>

<template>
  <div v-if="bars && focus" class="chart-legend" aria-live="off">
    <b>{{ focus.date }}</b><span v-if="focus.partialPeriod">未完整週期</span>
    <span>{{ t.open }} {{ format(focus.open) }}</span><span>{{ t.high }} {{ format(focus.high) }}</span>
    <span>{{ t.low }} {{ format(focus.low) }}</span><span>{{ t.close }} {{ format(focus.close) }}</span>
    <span>{{ index ? '市場成交股數' : t.volume }} {{ format(focus.volume) }}</span>
  </div>
  <div ref="host" class="chart-canvas" :class="{ 'market-chart': markets }" role="img" :aria-label="markets || index ? t.chartIndex : t.chartStock"></div>
  <p v-if="bars && candleCount < 2" class="chart-note">{{ candleCount ? t.shortHistory : index ? '此區間僅有收盤指數或成交量，尚無完整 K 線。' : t.noCandle }}</p>
  <div class="attribution"><a href="https://www.tradingview.com/" target="_blank" rel="noopener noreferrer">{{ t.tradingView }}</a></div>
</template>
