<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useTheme } from 'vuetify'
import { CandlestickSeries, ColorType, createChart, CrosshairMode, HistogramSeries, LineSeries } from 'lightweight-charts'
import type { IChartApi, ISeriesApi, MouseEventParams } from 'lightweight-charts'
import type { Market } from './types'
import { hasPrices } from './analysis'
import type { Bar } from './analysis'
import type { IndicatorLine } from './indicators'
import { format } from './quotes'
import { t } from './strings'
import { colors as themeColors } from './vuetify'

type ChartBar = Bar & { partialPeriod?: boolean }
const props = defineProps<{ bars?: ChartBar[]; markets?: Market[]; analytics?: IndicatorLine[]; index?: boolean }>()
const chartTheme = useTheme()
const colors = ['#b97a25', '#5876d7', '#9c61ce', '#1b8eaa', '#ca596a', '#578653', '#4777ab', '#a66861', '#517ec3']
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
const overlays = new Map<string, ISeriesApi<'Line' | 'Histogram'>>()
const indicatorPane = computed(() => props.analytics?.some(item => item.pane === 'indicator' &&
  props.bars?.some(bar => item.values.has(bar.date))) ?? false)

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
  const colors = chartTheme.current.value.dark ? themeColors.dark : themeColors.light
  chart?.applyOptions({
    layout: {
      background: { type: ColorType.Solid, color: colors.surface },
      textColor: colors.muted,
      panes: { separatorColor: colors.divider, separatorHoverColor: colors.soft },
    },
    grid: { vertLines: { color: colors.soft }, horzLines: { color: colors.soft } },
    rightPriceScale: { borderColor: colors.divider },
    timeScale: { borderColor: colors.divider },
  })
  line.applyOptions({ color: colors.primary })
}

function colorOf(index: number) {
  return colors[index % colors.length]
}

function paintIndicators() {
  const instance = chart
  if (!instance) return
  const bars = props.bars ?? []
  const lines = (props.analytics ?? []).filter(item => bars.some(bar => item.values.has(bar.date)))
  for (const [label, series] of overlays) {
    if (lines.some(item => item.label === label)) continue
    instance.removeSeries(series)
    overlays.delete(label)
  }
  lines.forEach(item => {
    const color = colorOf(props.analytics?.indexOf(item) ?? 0)
    const pane = item.pane === 'price' ? 0 : volume ? 2 : 1
    const options = { color, priceLineVisible: false, lastValueVisible: false }
    let series = overlays.get(item.label)
    if (!series) {
      series = item.histogram
        ? instance.addSeries(HistogramSeries, options, pane)
        : instance.addSeries(LineSeries, { ...options, lineWidth: 1, crosshairMarkerVisible: false }, pane)
      overlays.set(item.label, series)
    }
    series.applyOptions({ color })
    series.setData(bars.map(bar => {
      const value = item.values.get(bar.date)
      return value === undefined ? { time: bar.date } : { time: bar.date, value }
    }))
    if (pane > 0) instance.panes()[pane]?.setStretchFactor(0.4)
  })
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

  if (Boolean(volume) !== hasVolume.value) {
    for (const series of overlays.values()) chart.removeSeries(series)
    overlays.clear()
  }
  if (hasVolume.value && !volume) {
    volume = chart.addSeries(HistogramSeries, { priceFormat: { type: 'volume' }, priceLineVisible: false }, 1)
    chart.panes()[1]?.setStretchFactor(0.27)
  } else if (!hasVolume.value && volume) {
    chart.removeSeries(volume)
    volume = undefined
  }
  volume?.setData(points.map(b => b.volume == null ? { time: b.date } : { time: b.date, value: b.volume, color: color(b) }))
  paintIndicators()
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
  resizeFrame = requestAnimationFrame(() => {
    if ((props.bars?.length ?? 0) < 5 && !props.markets) fit()
  })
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
  }
  theme()
  paint()
  chart.subscribeCrosshairMove(crosshair)
  chart.timeScale().subscribeSizeChange(fitOnResize)
})
watch(() => [props.bars, props.markets, props.analytics], ([bars, markets], [previousBars, previousMarkets]) => {
  if (bars !== previousBars || markets !== previousMarkets) paint()
  else paintIndicators()
}, { flush: 'post' })
watch(chartTheme.current, () => { if (chart) theme() })
onBeforeUnmount(() => {
  chart?.unsubscribeCrosshairMove(crosshair)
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
    <span v-for="(item, i) in analytics" :key="item.label" class="indicator-value">
      <i :style="{ backgroundColor: colorOf(i) }" aria-hidden="true"></i>{{ item.label }} {{ format(item.values.get(focus.date)) }}
    </span>
  </div>
  <div ref="host" class="chart-canvas" :class="{ 'market-chart': markets, 'with-indicator': indicatorPane }" role="img" :aria-label="markets || index ? t.chartIndex : t.chartStock"></div>
  <p v-if="bars && candleCount < 2" class="chart-note">{{ candleCount ? t.shortHistory : index ? '此區間僅有收盤指數或成交量，尚無完整 K 線。' : t.noCandle }}</p>
  <div class="attribution"><a href="https://www.tradingview.com/" target="_blank" rel="noopener noreferrer">{{ t.tradingView }}</a></div>
</template>
