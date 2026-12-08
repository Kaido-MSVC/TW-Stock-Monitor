<script setup lang="ts">
import { VBtn } from 'vuetify/components/VBtn'
import PanelStatus from './PanelStatus.vue'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { mutate, request } from './api'
import { direction, format, signed } from './quotes'

interface Row {
  code?: string
  date?: string
  name?: string
  kind?: string
  value: number | null
  prior?: number
  yearAgo?: number
  change?: number
  yearly?: number
  up?: number
  down?: number
  flat?: number
  missing?: number
}
interface Feed { updated: string; rows: Row[] }
interface Reference { feeds: Feed[]; warning?: string }

const props = defineProps<{ exchange: 'listed' | 'otc' | 'otc-market'; code: string }>()
const source = computed(() => props.exchange === 'listed' ? '證交所 OpenAPI' : '櫃買中心 OpenAPI')
const isMarket = computed(() => props.exchange === 'otc-market')
const data = ref<Reference>()
const pending = ref(false)
const warning = ref('')
let active: AbortController | undefined
const profile = computed(() => data.value?.feeds[0]?.rows[0])
const revenue = computed(() => data.value?.feeds[1]?.rows ?? [])
const dividends = computed(() => data.value?.feeds[2]?.rows ?? [])
const investors = computed(() => revenue.value.filter(row =>
  ['外資及陸資合計', '投信', '自營商合計', '三大法人合計*'].includes(row.name ?? '')))
const timeFormat = new Intl.DateTimeFormat('zh-TW', { timeZone: 'Asia/Taipei', dateStyle: 'short', timeStyle: 'short', hourCycle: 'h23' })

function updated(i: number) {
  const value = data.value?.feeds[i]?.updated
  return value ? '下載 ' + timeFormat.format(new Date(value)) : '尚無快取'
}

async function load(refresh: boolean) {
  active?.abort()
  const controller = new AbortController()
  active = controller
  pending.value = true
  warning.value = ''
  const path = '/reference/' + props.exchange + '/' + encodeURIComponent(props.code)
  try {
    const result = refresh ? await mutate<Reference>(path, 'POST', {}, controller.signal) :
      await request<Reference>(path, controller.signal)
    if (!controller.signal.aborted) {
      data.value = result
      warning.value = result.warning ?? ''
    }
  } catch (error) {
    if (!controller.signal.aborted) warning.value = error instanceof Error ? error.message : '無法讀取資料。'
  } finally {
    if (active === controller) pending.value = false
  }
}
watch(() => [props.exchange, props.code], () => {
  data.value = undefined
  void load(false)
}, { immediate: true })
onBeforeUnmount(() => active?.abort())
</script>

<template>
  <section class="panel reference-panel" :aria-busy="pending">
    <div class="section-head">
      <h2>{{ isMarket ? '櫃買指數與法人買賣超' : '公司資料與公開公告' }}</h2>
      <VBtn type="button" :disabled="pending" :loading="pending" @click="load(true)">更新公開資料</VBtn>
    </div>
    <PanelStatus v-if="warning" tone="warning">{{ warning }}</PanelStatus>
    <template v-if="isMarket">
      <dl v-if="profile" class="stock-grid history-stats">
        <div><dt>櫃買指數</dt><dd>{{ format(profile.value) }} <span :class="direction(profile.change)">{{ signed(profile.change) }}</span></dd></div>
        <div><dt>上漲</dt><dd>{{ format(profile.up) }}</dd></div>
        <div><dt>下跌</dt><dd>{{ format(profile.down) }}</dd></div>
        <div><dt>平盤</dt><dd>{{ format(profile.flat) }}</dd></div>
        <div><dt>未成交或暫停</dt><dd>{{ format(profile.missing) }}</dd></div>
      </dl>
      <p class="chart-note">{{ source }} · 市場現況 {{ profile?.date ?? '暫無資料' }} · {{ updated(0) }}</p>
      <dl v-if="investors.length" class="stock-grid history-stats">
        <div v-for="row in investors" :key="row.name"><dt>{{ row.name?.replace('*', '') }}</dt><dd :class="direction(row.value)">{{ signed(row.value, ' 元') }}</dd></div>
      </dl>
      <p class="chart-note">上櫃市場法人買賣超 {{ investors[0]?.date ?? '暫無資料' }} · {{ updated(1) }}</p>
    </template>
    <template v-else>
      <dl v-if="profile" class="stock-grid history-stats">
        <div><dt>公司名稱</dt><dd>{{ profile.name }}</dd></div>
        <div><dt>{{ exchange === 'otc' ? '上櫃日' : '上市日' }}</dt><dd>{{ profile.date || '—' }}</dd></div>
        <div><dt>實收資本額</dt><dd>{{ format(profile.value, ' 元') }}</dd></div>
        <div><dt>產業</dt><dd>{{ revenue[0]?.kind || profile.kind || '—' }}</dd></div>
      </dl>
      <p class="chart-note">{{ source }} · 基本資料{{ profile ? '' : '暫無對應紀錄' }} · {{ updated(0) }}</p>
      <details class="history-import">
        <summary>月營收 · {{ updated(1) }}</summary>
        <div v-if="revenue.length" class="table-scroll financial-table" tabindex="0" role="region" aria-label="歷史月營收">
          <table>
            <thead><tr><th scope="col">年月</th><th scope="col">當月（仟元）</th><th scope="col">上月（仟元）</th><th scope="col">去年同月（仟元）</th><th scope="col">月增率</th><th scope="col">年增率</th></tr></thead>
            <tbody><tr v-for="row in revenue" :key="row.date"><td>{{ row.date }}</td><td>{{ format(row.value) }}</td>
              <td>{{ format(row.prior) }}</td><td>{{ format(row.yearAgo) }}</td><td>{{ signed(row.change, '%') }}</td><td>{{ signed(row.yearly, '%') }}</td></tr></tbody>
          </table>
        </div>
        <p v-else>暫無月營收資料。</p>
      </details>
      <details class="history-import">
        <summary>除權息預告 · {{ updated(2) }}</summary>
        <div v-if="dividends.length" class="table-scroll financial-table" tabindex="0" role="region" aria-label="除權息預告">
          <table>
            <thead><tr><th scope="col">交易日期</th><th scope="col">類別</th><th scope="col">每股現金股利</th></tr></thead>
            <tbody><tr v-for="(row, i) in dividends" :key="i"><td>{{ row.date }}</td><td>{{ row.kind }}</td><td>{{ format(row.value, ' 元') }}</td></tr></tbody>
          </table>
        </div>
        <p v-else>這份預告表暫無此標的資料。</p>
      </details>
    </template>
  </section>
</template>
