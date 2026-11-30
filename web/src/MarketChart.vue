<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { CandlestickSeries, ColorType, createChart, HistogramSeries, LineSeries } from 'lightweight-charts'
import type { IChartApi, MouseEventParams, Time } from 'lightweight-charts'
import type { Average, Market, Quote } from './types'
import { format } from './quotes'
import { t } from './strings'

const props = defineProps<{ quotes?: Quote[]; markets?: Market[]; dark: boolean; days: number; averages?: Average[] }>()
const colors = { up: '#d14a53', down: '#16966e', flat: '#838ba2', ma5: '#bb7b18', ma10: '#6780e2', ma20: '#9c61ce' }
const averageKeys: Average[] = ['ma5', 'ma10', 'ma20']
const host = ref<HTMLElement>()
const cursor = ref('')
const byDate = computed(() => new Map((props.quotes ?? []).map(q => [q.date, q])))
const focus = computed(() => byDate.value.get(cursor.value))
function isCandle(q: Quote) {
  const { open, high, low, close } = q
  return open != null && high != null && low != null && close != null && high >= Math.max(open, close) && low <= Math.min(open, close)
}
const candleCount = computed(() => (props.quotes ?? []).filter(isCandle).length)
let chart: IChartApi | undefined

function crosshair(event: MouseEventParams<Time>) {
  const time = event.time
  if (typeof time === 'string') cursor.value = time
  else if (typeof time === 'object') cursor.value = [time.year, String(time.month).padStart(2, '0'), String(time.day).padStart(2, '0')].join('-')
  else cursor.value = ''
}
function destroy() {
  chart?.unsubscribeCrosshairMove(crosshair)
  chart?.remove()
  chart = undefined
}
function paint() {
  destroy()
  cursor.value = ''
  if (!host.value || !(props.quotes?.length || props.markets?.length)) return
  const dark = props.dark
  const grid = dark ? '#293649' : '#e9edf4'
  const edge = dark ? '#39475e' : '#d7deea'
  const active = chart = createChart(host.value, {
    autoSize: true,
    layout: { background: { type: ColorType.Solid, color: dark ? '#192433' : '#ffffff' }, textColor: dark ? '#becbe1' : '#4f5e78', attributionLogo: true },
    grid: { vertLines: { color: grid }, horzLines: { color: grid } },
    rightPriceScale: { borderColor: edge },
    timeScale: { borderColor: edge, rightOffset: 3, maxBarSpacing: 26 },
    localization: { locale: 'zh-TW' },
  })
  if (props.markets) {
    const series = active.addSeries(LineSeries, { color: dark ? '#9baeff' : '#4054c6', lineWidth: 2 })
    series.setData(props.markets.map(m => ({ time: m.date, value: m.index })))
  } else if (props.quotes) {
    const bars = active.addSeries(CandlestickSeries, {
      upColor: colors.up, downColor: colors.down, wickUpColor: colors.up, wickDownColor: colors.down, borderVisible: false,
    })
    bars.setData(props.quotes.map(q => {
      const { date: time, open, high, low, close } = q
      if (!isCandle(q) || open == null || high == null || low == null || close == null) return { time }
      const color = q.change == null || q.change === 0 ? colors.flat : q.change > 0 ? colors.up : colors.down
      return { time, open, high, low, close, color, wickColor: color }
    }))
    const volume = active.addSeries(HistogramSeries, { priceFormat: { type: 'volume' }, priceLineVisible: false }, 1)
    volume.setData(props.quotes.map(q => q.volume == null ? { time: q.date } : {
      time: q.date, value: q.volume, color: q.change == null || q.change === 0 ? colors.flat : q.change > 0 ? colors.up : colors.down,
    }))
    active.panes()[1]?.setHeight(95)
    for (const key of averageKeys) {
      if (!props.averages?.includes(key)) continue
      const line = active.addSeries(LineSeries, { color: colors[key], lineWidth: 1, priceLineVisible: false, lastValueVisible: false })
      line.setData(props.quotes.flatMap(q => q[key] == null ? [] : [{ time: q.date, value: q[key] }]))
    }
  }
  fit()
  active.subscribeCrosshairMove(crosshair)
}
function fit() {
  const size = props.quotes?.length ?? props.markets?.length ?? 0
  if (size > props.days && props.days > 0) {
    chart?.timeScale().setVisibleLogicalRange({ from: size - props.days - 0.5, to: size })
  } else chart?.timeScale().fitContent()
}
onMounted(paint)
watch(() => [props.quotes, props.markets, props.dark, props.averages], paint, { flush: 'post' })
watch(() => props.days, fit)
onBeforeUnmount(destroy)
</script>

<template>
  <div v-if="quotes?.length || markets?.length">
    <div v-if="quotes" class="chart-legend" aria-live="off">
      <template v-if="focus">
        <b>{{ focus.date }}</b>
        <span>{{ t.open }} {{ format(focus.open) }}</span><span>{{ t.high }} {{ format(focus.high) }}</span>
        <span>{{ t.low }} {{ format(focus.low) }}</span><span>{{ t.close }} {{ format(focus.close) }}</span>
        <span>{{ t.volume }} {{ format(focus.volume) }}</span>
      </template>
      <span v-else>{{ t.maHint }}</span>
    </div>
    <div ref="host" class="chart-canvas" :class="{ 'market-chart': markets }" role="img" :aria-label="markets ? t.chartIndex : t.chartStock"></div>
    <p v-if="quotes && candleCount < 2" class="chart-note">{{ candleCount ? t.shortHistory : t.noCandle }}</p>
  </div>
  <p v-else class="chart-empty">{{ markets ? t.noIndex : t.noCandle }}</p>
  <div class="attribution"><a href="https://www.tradingview.com/" target="_blank" rel="noopener noreferrer">{{ t.tradingView }}</a></div>
</template>
