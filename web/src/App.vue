<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useTheme } from 'vuetify'
import { VApp } from 'vuetify/components/VApp'
import { VBtn } from 'vuetify/components/VBtn'
import { VMain } from 'vuetify/components/VMain'
import { VProgressLinear } from 'vuetify/components/VProgressLinear'
import { VTextField } from 'vuetify/components/VTextField'
import PanelEmpty from './PanelEmpty.vue'
import PanelStatus from './PanelStatus.vue'
import Chart from './MarketChart.vue'
import HistoryPanel from './HistoryPanel.vue'
import QuoteTable from './QuoteTable.vue'
import ReferencePanel from './ReferencePanel.vue'
import { connect, downloadCSV, mutate, request } from './api'
import { amount, direction, format, signed, sortQuotes } from './quotes'
import type { SortKey } from './quotes'
import type { Dashboard, Quote, Settings } from './types'
import { t } from './strings'

const views = ['overview','stocks','detail','watch','index','settings','about'] as const
type View = typeof views[number]
const icons = [
  'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',
  'M3 5h18 M3 12h18 M3 19h18 M9 5v14 M16 5v14',
  'M3 19V5 M3 19h18 M6 15l5-5 4 3 6-7',
  'm12 3 2.8 5.7 6.2.9-4.5 4.4 1.1 6.2-5.6-3-5.6 3 1.1-6.2L3 9.6l6.2-.9z',
  'M3 18h18 M6 15v-4 M12 15V8 M18 15V5',
  'M4 6h16 M4 12h16 M4 18h16 M9 4v4 M15 10v4 M8 16v4',
  'M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20z M12 11v6 M12 7h.01',
]
const sources = [
  { name: t.quoteData, code: 'STOCK_DAY_ALL', id: 11549 },
  { name: t.ratioData, code: 'BWIBBU_ALL', id: 11547 },
  { name: t.marketData, code: 'FMTQIK', id: 11672 },
  { name: '發行量加權股價指數歷史資料', code: 'MI_5MINS_HIST', id: 11755 },
  { name: '上櫃股票收盤行情', code: 'tpex_mainboard_daily_close_quotes', id: 11371 },
  { name: '上櫃股票估值', code: 'tpex_mainboard_peratio_analysis', id: 11373 },
  { name: '上櫃股票市場現況', code: 'tpex_mainborad_highlight', id: 11369 },
  { name: '上櫃三大法人買賣金額彙總', code: 'tpex_3insti_summary', id: 11743 },
  { name: '上市公司基本資料', code: 't187ap03_L', id: 18419 },
  { name: '上櫃公司基本資料', code: 'mopsfin_t187ap03_O', id: 25036 },
  { name: '上市公司月營收', code: 't187ap05_L', id: 18420 },
  { name: '上櫃公司月營收', code: 'mopsfin_t187ap05_O', id: 56510 },
  { name: '上市除權息預告', code: 'TWT48U_ALL', id: 89748 },
  { name: '上櫃除權息預告', code: 'tpex_exright_prepost', id: 11634 },
]
const view = ref<View>('overview')
const dashboard = ref<Dashboard>({ date:'', downloaded:'', ratioDate:'', quotes:[], markets:[], watchlist:[] })
const settings = ref<Settings>({ theme:'system', auto:false })
const version = ref('')
const search = ref('')
const symbol = ref('')
const history = ref<Quote[]>([])
const lookupCode = ref('')
const stockMetrics = ['open','high','low','volume','value','trades','pe','yield','pb'] as const
const page = ref(1)
const pageSize = 25
const maxPE = ref<number | ''>('')
const stockExchange = ref<'all' | 'listed' | 'otc'>('all')
const overviewExchange = ref<'listed' | 'otc'>('listed')
const minYield = ref<number | ''>('')
const sorted = ref<{key:SortKey;desc:boolean}>({ key:'code', desc:false })
const popularSort = ref<{key:SortKey;desc:boolean}>({ key:'volume', desc:true })
const loading = ref(true)
const updating = ref(false)
const saving = ref(false)
const exited = ref(false)
const message = ref('')
const problem = ref('')
const theme = useTheme()
const dark = computed(() => theme.current.value.dark)
const pageTitle = ref<HTMLElement>()
let historyRequest: AbortController | undefined
let refreshTimer: number | undefined

const market = computed(() => dashboard.value.markets.at(-1))
const timeFormat = new Intl.DateTimeFormat('zh-TW', { timeZone:'Asia/Taipei',dateStyle:'short',timeStyle:'short',hourCycle:'h23' })
function showTime(value?: string) { return value ? timeFormat.format(new Date(value)) : t.none }
const lastUpdate = computed(() => dashboard.value.update?.downloaded ?? dashboard.value.downloaded)
const marketQuotes = computed(() => dashboard.value.quotes.filter(q =>
  (q.exchange ?? 'listed') === overviewExchange.value))
const watched = computed(() => new Set(dashboard.value.watchlist))
const quoteCodes = computed(() => new Set(dashboard.value.quotes.map(q => q.code)))
const stale = computed(() => dashboard.value.watchlist.filter(code => !quoteCodes.value.has(code) && code.includes(search.value.trim().toUpperCase())))
const list = computed(() => sortQuotes(
  dashboard.value.quotes.filter(q => view.value === 'watch' ? watched.value.has(q.code) :
    stockExchange.value === 'all' || (q.exchange ?? 'listed') === stockExchange.value),
  search.value, sorted.value.key, sorted.value.desc,
  view.value === 'stocks' && maxPE.value !== '' ? maxPE.value : null,
  view.value === 'stocks' && minYield.value !== '' ? minYield.value : null,
))
const pages = computed(() => Math.max(1, Math.ceil(list.value.length / pageSize)))
const rows = computed(() => list.value.slice((page.value - 1) * pageSize, page.value * pageSize))
const popular = computed(() => sortQuotes(marketQuotes.value.filter(q => q[popularSort.value.key] != null),
  '',popularSort.value.key,popularSort.value.desc,null,null).slice(0,8))
const latest = computed(() => dashboard.value.quotes.find(q => q.code === symbol.value) ?? history.value.at(-1))
const breadth = computed(() => {
  const result = { up:0, down:0, flat:0, missing:0 }
  for (const q of marketQuotes.value) result[q.change == null ? 'missing' : q.change === 0 ? 'flat' : q.change > 0 ? 'up' : 'down']++
  return result
})
watch(() => settings.value.theme, value => void theme.change(value), { immediate:true })
watch(dark, value => { document.documentElement.dataset.theme = value ? 'dark' : 'light' }, { immediate:true })
watch([search,maxPE,minYield,sorted,view,stockExchange], () => { page.value = 1 })
watch(pages, value => { page.value = Math.min(page.value,value) })

async function reload() { dashboard.value = await request<Dashboard>('/dashboard') }
function fail(error: unknown) {
  problem.value = error instanceof Error && error.message !== 'Failed to fetch' ? error.message : t.failed
}
async function exportCSV(code?: string) {
  try { await downloadCSV(code) }
  catch (error) { fail(error) }
}
function go(id: View) {
  view.value = id
  search.value = ''
  if (id === 'detail' && symbol.value && !dashboard.value.quotes.some(q => q.code === symbol.value)) void loadHistory()
  else historyRequest?.abort()
  window.scrollTo(0,0)
  void nextTick(() => pageTitle.value?.focus({ preventScroll: true }))
}
function searchStocks() {
  if (view.value !== 'stocks' && view.value !== 'watch') {
    stockExchange.value = 'all'
    view.value = 'stocks'
  }
}
function selectStock(code: string) {
  if (symbol.value !== code) history.value = []
  symbol.value = code
  go('detail')
}
async function loadHistory() {
  historyRequest?.abort()
  const controller = new AbortController()
  historyRequest = controller
  try {
    const data = await request<Quote[]>('/history/' + encodeURIComponent(symbol.value),controller.signal)
    if (!controller.signal.aborted) history.value = data
  } catch (error) {
    if (!controller.signal.aborted) fail(error)
  }
}
function sort(key: SortKey, overview = false) {
  const state = overview ? popularSort : sorted
  state.value = { key, desc:key === state.value.key ? !state.value.desc : key !== 'code' && key !== 'name' }
}
const pending = new Set<string>()
async function toggleWatch(code: string) {
  if (pending.has(code)) return
  pending.add(code)
  try {
    const add = !watched.value.has(code)
    await mutate('/watchlist/' + encodeURIComponent(code),'PUT',{ add })
    dashboard.value.watchlist = add
      ? [...new Set([...dashboard.value.watchlist,code])]
      : dashboard.value.watchlist.filter(id => id !== code)
  } catch (error) { fail(error) }
  finally { pending.delete(code) }
}
async function update() {
  if (updating.value || exited.value) return
  problem.value = ''
  message.value = t.refreshing
  updating.value = true
  try {
    await mutate('/update','POST')
    await reload()
    if (view.value === 'detail' && symbol.value && !latest.value) await loadHistory()
    message.value = dashboard.value.update?.warning ?? t.didUpdate
  } catch (error) { message.value = ''; fail(error) }
  finally { updating.value = false }
}
async function cancel() {
  try { await mutate('/cancel','POST'); if (updating.value) message.value = t.canceling }
  catch (error) { fail(error) }
}
const themeOptions: Settings['theme'][] = ['system','light','dark']
async function applySettings(next: Settings) {
  if (saving.value) return
  saving.value = true
  try {
    settings.value = await mutate<Settings>('/settings','PUT',next)
    problem.value = ''
    message.value = t.settingsSaved
  } catch (error) { fail(error) }
  finally { saving.value = false }
}
function cycleTheme() {
  void applySettings({ ...settings.value, theme:themeOptions[(themeOptions.indexOf(settings.value.theme) + 1) % 3] })
}
async function quit() {
  if (!window.confirm(t.quitConfirm)) return
  try { await mutate('/quit','POST'); exited.value = true }
  catch (error) { fail(error) }
}
async function initialize() {
  loading.value = true
  problem.value = ''
  try {
    const [session, stored] = await Promise.all([connect(), request<Settings>('/settings'), reload()])
    version.value = session.version
    settings.value = stored
  } catch (error) { fail(error) }
  finally { loading.value = false }
}
async function checkForAutoUpdate() {
  if (!settings.value.auto || updating.value || exited.value || document.hidden) return
  try {
    const meta = await request<Pick<Dashboard, 'downloaded'>>('/metadata')
    if (meta.downloaded === lastUpdate.value) return
    await reload()
    if (view.value === 'detail' && symbol.value && !latest.value) await loadHistory()
  } catch (error) { fail(error) }
}
onMounted(() => {
  refreshTimer = window.setInterval(() => void checkForAutoUpdate(),60_000)
  void initialize()
})
onBeforeUnmount(() => {
  clearInterval(refreshTimer)
  historyRequest?.abort()
})
</script>

<template>
  <VApp>
  <div v-if="exited" class="exited"><img src="/mark.svg" alt="" width="48" height="48"><h1>{{ t.product }}</h1><p role="status">{{ t.quitDone }}</p></div>
  <div v-else class="shell">
    <a class="skip-link" href="#main-content">跳至主要內容</a>
    <aside class="sidebar">
      <button class="brand" type="button" @click="go('overview')"><img src="/mark.svg" alt="" width="38" height="38"><span><strong>{{ t.product }}</strong><small>{{ t.subbrand }}</small></span></button>
      <nav :aria-label="t.workspace">
        <template v-for="(id,i) of views" :key="id">
          <p v-if="i === 0 || i === 5">{{ i === 0 ? t.workspace : t.help }}</p>
          <VBtn class="nav-item" variant="text" block :aria-current="view === id ? 'page' : undefined" @click="go(id)">
            <svg aria-hidden="true" class="nav-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path :d="icons[i]" /></svg>
            {{ id === 'index' ? '加權指數' : t[id] }}
          </VBtn>
        </template>
      </nav>
      <div class="sidebar-foot"><small>{{ t.dataOrigin }}</small><span>證交所／櫃買中心 OpenAPI</span><small v-if="version">v{{ version }}</small></div>
    </aside>
    <div class="workspace">
      <header class="toolbar">
        <form class="search" role="search" @submit.prevent="searchStocks">
          <VTextField v-model="search" type="search" maxlength="80" :placeholder="t.search" :aria-label="t.search"
            density="compact" variant="outlined" rounded="lg" hide-details @update:model-value="searchStocks">
            <template #prepend-inner>
              <svg aria-hidden="true" viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="10" cy="10" r="6" /><path d="m14.5 14.5 5 5" /></svg>
            </template>
          </VTextField>
        </form>
        <div class="toolbar-actions">
          <span class="download-time"><small>{{ t.updated }}</small><time :datetime="lastUpdate">{{ showTime(lastUpdate) }}</time></span>
          <VBtn class="toolbar-theme" :aria-label="t.theme + ' ' + t[settings.theme]" :disabled="loading || saving" @click="cycleTheme">{{ t[settings.theme] }}</VBtn>
          <VBtn v-if="updating" @click="cancel">{{ t.cancel }}</VBtn>
          <VBtn v-else color="primary" variant="flat" :disabled="loading" @click="update">{{ t.update }}</VBtn>
        </div>
      </header>
      <VMain id="main-content" tabindex="-1">
        <VProgressLinear v-if="loading || updating" class="shell-progress" indeterminate color="primary" :aria-label="updating ? t.updating : t.checkCache" />
        <PanelStatus v-if="problem" tone="error">{{ problem }} <VBtn v-if="!version" variant="text" @click="initialize">{{ t.retry }}</VBtn></PanelStatus>
        <PanelStatus v-else-if="message" :tone="message === dashboard.update?.warning ? 'warning' : message === t.didUpdate || message === t.settingsSaved ? 'success' : 'info'">{{ message }}</PanelStatus>
        <PanelStatus v-else-if="dashboard.update?.warning" tone="warning">{{ dashboard.update.warning }}</PanelStatus>
        <div class="page-heading">
          <div><h1 ref="pageTitle" tabindex="-1">{{ view === 'index' ? '加權指數歷史分析' : view === 'detail' && latest ? latest.name : t[view] }} <span v-if="view === 'detail' && symbol" class="symbol">{{ symbol }}</span></h1>
            <p v-if="view === 'overview'">{{ t.overviewHint }}</p><p v-if="view === 'detail' && latest">{{ latest.date }} · {{ latest.exchange === 'otc' ? '上櫃' : '上市' }} · {{ t.rawPrice }}</p></div>
          <div v-if="view === 'overview' || view === 'stocks'" class="heading-actions">
            <span class="date-chip" :title="'下載 ' + showTime(dashboard.downloaded)">上市 <strong>{{ dashboard.date || t.none }}</strong></span>
            <span class="date-chip" :title="'下載 ' + showTime(dashboard.otc?.downloaded)">上櫃 <strong>{{ dashboard.otc?.date || t.none }}</strong></span>
          </div>
          <div v-if="view === 'detail' && latest" class="heading-actions">
            <VBtn type="button" :aria-pressed="watched.has(latest.code)" @click="toggleWatch(latest.code)">{{ watched.has(latest.code) ? '★ ' + t.watchRemove : '☆ ' + t.watchAdd }}</VBtn>
            <VBtn type="button" @click="exportCSV(latest.code)">{{ t.export }}</VBtn>
          </div>
          <VBtn v-if="view === 'watch' && dashboard.watchlist.length" type="button" @click="exportCSV()">{{ t.export }}</VBtn>
        </div>
        <template v-if="view === 'overview'">
          <div class="chart-options market-selector" role="group" aria-label="市場">
            <VBtn type="button" :aria-pressed="overviewExchange === 'listed'" @click="overviewExchange = 'listed'">上市</VBtn>
            <VBtn type="button" :aria-pressed="overviewExchange === 'otc'" @click="overviewExchange = 'otc'">上櫃</VBtn>
          </div>
          <div v-if="overviewExchange === 'listed' && (dashboard.date || market)" class="panel summary">
            <section class="metric metric-index"><h2>{{ t.marketIndex }}</h2><strong>{{ format(market?.index) }}</strong><small :class="direction(market?.change)">{{ signed(market?.change) }} <span v-if="market?.percent != null">({{ signed(market?.percent, '%') }})</span></small></section>
            <section class="metric"><h2>{{ t.value }}</h2><strong>{{ amount(market?.value) }}</strong><small>{{ t.currency }}</small></section>
            <section class="metric"><h2>{{ t.volume }}</h2><strong>{{ amount(market?.volume) }}</strong><small>{{ t.shares }} · {{ format(market?.trades) }} {{ t.transactions }}</small></section>
            <section class="metric"><h2>{{ t.breadth }}</h2><strong class="breadth"><span class="up">{{ dashboard.date ? '+' + breadth.up : '—' }}</span><span class="down">{{ dashboard.date ? '−' + breadth.down : '—' }}</span></strong><small>{{ t.flat }} {{ dashboard.date ? breadth.flat : '—' }} · {{ t.missing }} {{ dashboard.date ? breadth.missing : '—' }}</small></section>
          </div>
          <PanelEmpty v-if="!(overviewExchange === 'listed' ? dashboard.date : dashboard.otc?.date)"
            class="panel onboarding" :title="loading ? t.checkCache : t.emptyTitle">
            {{ loading ? '正在讀取本機行情快取。' : t.emptyBody }}
            <template #actions>
              <VBtn color="primary" variant="flat" :disabled="loading || updating" @click="update">{{ updating ? t.updating : t.update }}</VBtn>
            </template>
          </PanelEmpty>
          <ReferencePanel v-if="overviewExchange === 'otc'" exchange="otc-market" code="market" />
          <section v-if="overviewExchange === 'listed' && dashboard.markets.length" class="panel chart-panel">
            <div class="section-head"><h2>{{ t.chartIndex }}</h2><div class="chart-options"><small>{{ t.marketDay }} {{ market?.date }}</small><VBtn color="primary" variant="text" type="button" @click="go('index')">歷史 K 線 →</VBtn></div></div><Chart :markets="dashboard.markets" :dark="dark" />
          </section>
          <p v-if="overviewExchange === 'listed' && dashboard.date" class="chart-note">上市法人買賣超請查閱<a href="https://www.twse.com.tw/zh/trading/foreign/bfi82u.html" target="_blank" rel="noopener noreferrer">證交所官方報表</a>。</p>
          <section v-if="marketQuotes.length" class="panel">
            <div class="section-head"><h2>盤後排行</h2><div class="chart-options">
              <VBtn type="button" :aria-pressed="popularSort.key === 'volume'" @click="popularSort = { key: 'volume', desc: true }">成交量</VBtn>
              <VBtn type="button" :aria-pressed="popularSort.key === 'percent' && popularSort.desc" @click="popularSort = { key: 'percent', desc: true }">漲幅</VBtn>
              <VBtn type="button" :aria-pressed="popularSort.key === 'percent' && !popularSort.desc" @click="popularSort = { key: 'percent', desc: false }">跌幅</VBtn>
              <VBtn color="primary" variant="text" type="button" @click="stockExchange = overviewExchange; go('stocks')">{{ t.seeAll }} →</VBtn>
            </div></div>
            <QuoteTable v-if="popular.length" compact :rows="popular" :watchlist="dashboard.watchlist" :sort-key="popularSort.key" :desc="popularSort.desc" @select="selectStock" @toggle="toggleWatch" @sort="sort($event,true)" />
            <PanelEmpty v-else>暫無可排行的數值。</PanelEmpty>
          </section>
        </template>
        <template v-else-if="view === 'stocks' || view === 'watch'">
          <section class="panel">
            <div v-if="view === 'stocks'" class="filters"><strong>{{ t.filters }}</strong>
              <label>市場 <select v-model="stockExchange"><option value="all">全部</option><option value="listed">上市</option><option value="otc">上櫃</option></select></label>
              <label>{{ t.maxPE }} <input v-model.number="maxPE" type="number" min="0" step="any"></label>
              <label>{{ t.minYield }} <input v-model.number="minYield" type="number" min="0" step="any"></label>
              <VBtn type="button" color="primary" variant="text" @click="maxPE = ''; minYield = ''; search = ''; stockExchange = 'all'">{{ t.reset }}</VBtn>
            </div>
            <QuoteTable v-if="rows.length" :rows="rows" :watchlist="dashboard.watchlist" :sort-key="sorted.key" :desc="sorted.desc" @select="selectStock" @toggle="toggleWatch" @sort="sort" />
            <PanelEmpty v-else-if="view === 'stocks' || !stale.length">{{ view === 'watch' && !dashboard.watchlist.length ? t.watchEmpty : t.noMatches }}</PanelEmpty>
            <div v-for="code of view === 'watch' ? stale : []" :key="code" class="filters"><button class="code-link" type="button" @click="selectStock(code)">{{ code }}</button><small>{{ t.staleWatch }}</small><VBtn type="button" color="primary" variant="text" @click="toggleWatch(code)">{{ t.watchRemove }}</VBtn></div>
            <div v-if="list.length" class="pager"><span>{{ t.count(list.length) }}</span><VBtn type="button" :disabled="page <= 1" @click="page--">{{ t.prev }}</VBtn><span>{{ page }} / {{ pages }}</span><VBtn type="button" :disabled="page >= pages" @click="page++">{{ t.next }}</VBtn></div>
          </section>
        </template>
        <template v-else-if="view === 'detail'">
          <section v-if="latest" class="panel detail-summary"><div class="stock-price"><small>{{ t.close }}</small><strong>{{ format(latest.close) }}</strong><b :class="direction(latest.change)">{{ signed(latest.change) }} · {{ signed(latest.percent, '%') }}</b></div>
            <dl class="stock-grid"><div v-for="key in stockMetrics" :key="key"><dt>{{ t[key] }}</dt><dd>{{ format(latest[key],key === 'yield' ? '%' : '') }}</dd></div></dl>
          </section>
          <form class="history-lookup chart-options" @submit.prevent="selectStock(lookupCode.trim().toUpperCase())">
            <label class="history-filter">證券代號 <input v-model="lookupCode" maxlength="12" pattern="[0-9A-Za-z]{2,12}" placeholder="例如 2330" required></label>
            <VBtn type="submit">查詢個股</VBtn>
          </form>
          <HistoryPanel v-if="symbol" :key="symbol" :code="symbol" :dark="dark" :otc="latest?.exchange === 'otc'" :snapshot="lastUpdate" @refreshed="reload().catch(fail)" />
          <PanelEmpty v-else class="panel">{{ t.noDetail }}</PanelEmpty>
          <ReferencePanel v-if="latest" :code="latest.code" :exchange="latest.exchange ?? 'listed'" />
        </template>
        <HistoryPanel v-else-if="view === 'index'" code="TAIEX" :dark="dark" :snapshot="lastUpdate" />
        <section v-else-if="view === 'settings'" class="panel">
          <div class="setting-row"><h2>{{ t.theme }}</h2><div class="theme-options"><VBtn v-for="option in themeOptions" :key="option" type="button" :aria-pressed="settings.theme === option" :disabled="saving || loading" @click="applySettings({ ...settings, theme:option })">{{ t[option] }}</VBtn></div></div>
          <label class="setting-row"><div><strong>{{ t.auto }}</strong><p>{{ t.autoHint }}</p></div><input type="checkbox" :checked="settings.auto" :disabled="saving || loading" @change="applySettings({ ...settings, auto:($event.target as HTMLInputElement).checked })"></label>
          <div class="setting-row"><div><h2>{{ t.localData }}</h2><code>%LOCALAPPDATA%\TWStockMonitor</code></div></div>
          <div class="setting-row"><h2>{{ t.quit }}</h2><VBtn color="error" type="button" @click="quit">{{ t.quit }}</VBtn></div>
        </section>
        <section v-else class="panel about-panel">
          <h2>{{ t.product }} <small>v{{ version }}</small></h2><p>{{ t.notice }}</p><h3>{{ t.sources }}</h3>
          <p>{{ t.source }}／證券櫃檯買賣中心／{{ t.provider }} · <a href="https://data.gov.tw/license" target="_blank" rel="noopener noreferrer">{{ t.openLicense }}</a></p>
          <ul><li v-for="source of sources" :key="source.id"><a :href="'https://data.gov.tw/dataset/' + source.id" target="_blank" rel="noopener noreferrer">{{ source.name }}</a> ({{ source.code }})</li></ul>
          <p>{{ t.noClosing }}</p><p><a href="https://www.tradingview.com/" target="_blank" rel="noopener noreferrer">{{ t.tradingView }}</a> · Apache-2.0</p>
        </section>
        <footer><span>{{ t.notice }}</span><a href="https://data.gov.tw/license" target="_blank" rel="noopener noreferrer">證交所／櫃買中心 · {{ t.openLicense }}</a></footer>
      </VMain>
    </div>
  </div>
  </VApp>
</template>
