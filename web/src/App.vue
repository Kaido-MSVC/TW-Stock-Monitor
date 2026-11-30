<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Chart from './MarketChart.vue'
import QuoteTable from './QuoteTable.vue'
import { connect, downloadCSV, mutate, request } from './api'
import { amount, direction, format, signed, sortQuotes } from './quotes'
import type { SortKey } from './quotes'
import type { Average, Dashboard, Quote, Settings } from './types'
import { t } from './strings'

const views = ['overview','stocks','detail','watch','settings','about'] as const
type View = typeof views[number]
const icons = ['▦','☷','⌁','☆','⚙','ⓘ']
const sources = [
  { name: t.quoteData, code: 'STOCK_DAY_ALL', id: 11549 },
  { name: t.ratioData, code: 'BWIBBU_ALL', id: 11547 },
  { name: t.marketData, code: 'FMTQIK', id: 11672 },
]
const view = ref<View>('overview')
const dashboard = ref<Dashboard>({ date:'', downloaded:'', ratioDate:'', quotes:[], markets:[], watchlist:[] })
const settings = ref<Settings>({ theme:'system', auto:false })
const version = ref('')
const search = ref('')
const symbol = ref('')
const history = ref<Quote[]>([])
const days = ref(0)
const chartKeys: Average[] = ['ma5','ma10','ma20']
const averages = ref<Average[]>([...chartKeys])
const stockMetrics = ['open','high','low','volume','value','trades','pe','yield','pb'] as const
const page = ref(1)
const pageSize = 25
const maxPE = ref<number | ''>('')
const minYield = ref<number | ''>('')
const sorted = ref<{key:SortKey;desc:boolean}>({ key:'code', desc:false })
const popularSort = ref<{key:SortKey;desc:boolean}>({ key:'value', desc:true })
const loading = ref(true)
const loadingHistory = ref(false)
const updating = ref(false)
const saving = ref(false)
const exited = ref(false)
const message = ref('')
const problem = ref('')
const media = matchMedia('(prefers-color-scheme: dark)')
const systemDark = ref(media.matches)
const dark = computed(() => settings.value.theme === 'dark' || settings.value.theme === 'system' && systemDark.value)
let historyRequest: AbortController | undefined
let refreshTimer: number | undefined

const market = computed(() => dashboard.value.markets.at(-1))
const downloaded = computed(() => dashboard.value.downloaded
  ? new Intl.DateTimeFormat('zh-TW', { timeZone:'Asia/Taipei',dateStyle:'short',timeStyle:'short',hourCycle:'h23' }).format(new Date(dashboard.value.downloaded)) : t.none)
const watched = computed(() => new Set(dashboard.value.watchlist))
const quoteCodes = computed(() => new Set(dashboard.value.quotes.map(q => q.code)))
const stale = computed(() => dashboard.value.watchlist.filter(code => !quoteCodes.value.has(code) && code.includes(search.value.trim().toUpperCase())))
const list = computed(() => sortQuotes(
  view.value === 'watch' ? dashboard.value.quotes.filter(q => watched.value.has(q.code)) : dashboard.value.quotes,
  search.value, sorted.value.key, sorted.value.desc,
  view.value === 'stocks' && maxPE.value !== '' ? maxPE.value : null,
  view.value === 'stocks' && minYield.value !== '' ? minYield.value : null,
))
const pages = computed(() => Math.max(1, Math.ceil(list.value.length / pageSize)))
const rows = computed(() => list.value.slice((page.value - 1) * pageSize, page.value * pageSize))
const popular = computed(() => sortQuotes(dashboard.value.quotes,'',popularSort.value.key,popularSort.value.desc,null,null).slice(0,8))
const latest = computed(() => dashboard.value.quotes.find(q => q.code === symbol.value) ?? history.value.at(-1))
const breadth = computed(() => {
  const result = { up:0, down:0, flat:0, missing:0 }
  for (const q of dashboard.value.quotes) result[q.change == null ? 'missing' : q.change === 0 ? 'flat' : q.change > 0 ? 'up' : 'down']++
  return result
})
const ranges = computed(() => [5,20,60,120,250].filter(n => n < history.value.length))
watch(dark, value => { document.documentElement.dataset.theme = value ? 'dark' : 'light' }, { immediate:true })
watch([search,maxPE,minYield,sorted,view], () => { page.value = 1 })
watch(pages, value => { page.value = Math.min(page.value,value) })

function themeChanged(e: MediaQueryListEvent) { systemDark.value = e.matches }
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
  if (id === 'detail' && symbol.value) void loadHistory()
  window.scrollTo(0,0)
}
function searchStocks() { if (view.value !== 'watch') view.value = 'stocks' }
function selectStock(code: string) {
  if (symbol.value !== code) { history.value = []; days.value = 0 }
  symbol.value = code
  go('detail')
}
async function loadHistory() {
  historyRequest?.abort()
  const controller = new AbortController()
  historyRequest = controller
  loadingHistory.value = true
  try {
    const data = await request<Quote[]>('/history/' + encodeURIComponent(symbol.value),controller.signal)
    if (!controller.signal.aborted) history.value = data
  } catch (error) {
    if (!controller.signal.aborted) fail(error)
  } finally {
    if (!controller.signal.aborted) loadingHistory.value = false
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
    if (view.value === 'detail' && symbol.value) await loadHistory()
    message.value = t.didUpdate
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
function toggleAverage(key: Average) {
  averages.value = averages.value.includes(key) ? averages.value.filter(x => x !== key) : [...averages.value,key]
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
    if (meta.downloaded === dashboard.value.downloaded) return
    await reload()
    if (view.value === 'detail' && symbol.value) await loadHistory()
  } catch (error) { fail(error) }
}
onMounted(() => {
  media.addEventListener('change',themeChanged)
  refreshTimer = window.setInterval(() => void checkForAutoUpdate(),60_000)
  void initialize()
})
onBeforeUnmount(() => {
  media.removeEventListener('change',themeChanged)
  clearInterval(refreshTimer)
  historyRequest?.abort()
})
</script>

<template>
  <div v-if="exited" class="exited"><img src="/mark.svg" alt="" width="48" height="48"><h1>{{ t.product }}</h1><p role="status">{{ t.quitDone }}</p></div>
  <div v-else class="shell">
    <aside class="sidebar">
      <button class="brand" type="button" @click="go('overview')"><img src="/mark.svg" alt="" width="38" height="38"><span><strong>{{ t.product }}</strong><small>{{ t.subbrand }}</small></span></button>
      <nav :aria-label="t.workspace">
        <template v-for="(id,i) of views" :key="id">
          <p v-if="i === 0 || i === 4">{{ i === 0 ? t.workspace : t.help }}</p>
          <button type="button" :aria-current="view === id ? 'page' : undefined" @click="go(id)"><span aria-hidden="true" class="nav-icon">{{ icons[i] }}</span>{{ t[id] }}</button>
        </template>
      </nav>
      <div class="sidebar-foot"><small>{{ t.dataOrigin }}</small><span>{{ t.source }} OpenAPI</span><small v-if="version">v{{ version }}</small></div>
    </aside>
    <div class="workspace">
      <header class="toolbar">
        <form class="search" role="search" @submit.prevent="searchStocks"><span aria-hidden="true" class="search-icon">⌕</span><input v-model="search" type="search" maxlength="80" :placeholder="t.search" :aria-label="t.search" @input="searchStocks"></form>
        <div class="toolbar-actions">
          <span class="download-time"><small>{{ t.updated }}</small><time :datetime="dashboard.downloaded">{{ downloaded }}</time></span>
          <button class="icon-button" type="button" :aria-label="t.theme + ' ' + t[settings.theme]" :title="t[settings.theme]" :disabled="loading || saving" @click="cycleTheme">{{ dark ? '☾' : '☼' }}</button>
          <button class="icon-button gear" type="button" :aria-label="t.settings" @click="go('settings')">⚙</button>
          <button v-if="updating" type="button" class="button" @click="cancel">{{ t.cancel }}</button>
          <button v-else class="button primary" type="button" :disabled="loading" @click="update"><span aria-hidden="true">↻</span> {{ t.update }}</button>
        </div>
      </header>
      <main>
        <div v-if="problem" class="status error" role="alert">{{ problem }} <button v-if="!version" type="button" class="text-button" @click="initialize">{{ t.retry }}</button></div>
        <div v-else-if="message" class="status" role="status">{{ message }}</div>
        <div class="page-heading">
          <div><h1>{{ view === 'detail' && latest ? latest.name : t[view] }} <span v-if="view === 'detail' && latest" class="symbol">{{ latest.code }}</span></h1>
            <p v-if="view === 'overview'">{{ t.overviewHint }}</p><p v-if="view === 'detail' && latest">{{ latest.date }} · {{ t.rawPrice }}</p></div>
          <span v-if="view === 'overview' || view === 'stocks'" class="date-chip">{{ t.tradingDay }} <strong>{{ dashboard.date || t.none }}</strong></span>
          <div v-if="view === 'detail' && latest" class="heading-actions">
            <button type="button" class="button" :aria-pressed="watched.has(latest.code)" @click="toggleWatch(latest.code)">{{ watched.has(latest.code) ? '★ ' + t.watchRemove : '☆ ' + t.watchAdd }}</button>
            <button class="button" type="button" @click="exportCSV(latest.code)">{{ t.export }}</button>
          </div>
          <button v-if="view === 'watch' && dashboard.watchlist.length" class="button" type="button" @click="exportCSV()">{{ t.export }}</button>
        </div>
        <template v-if="view === 'overview'">
          <div class="summary">
            <section class="panel metric"><h2>{{ t.marketIndex }}</h2><strong>{{ format(market?.index) }}</strong><small :class="direction(market?.change)">{{ signed(market?.change) }} <span v-if="market?.percent != null">({{ signed(market?.percent, '%') }})</span></small></section>
            <section class="panel metric"><h2>{{ t.value }}</h2><strong>{{ amount(market?.value) }}</strong><small>{{ t.currency }}</small></section>
            <section class="panel metric"><h2>{{ t.volume }}</h2><strong>{{ amount(market?.volume) }}</strong><small>{{ t.shares }} · {{ format(market?.trades) }} {{ t.transactions }}</small></section>
            <section class="panel metric"><h2>{{ t.breadth }}</h2><strong class="breadth"><span class="up">{{ dashboard.date ? '+' + breadth.up : '—' }}</span><span class="down">{{ dashboard.date ? '−' + breadth.down : '—' }}</span></strong><small>{{ t.flat }} {{ dashboard.date ? breadth.flat : '—' }} · {{ t.missing }} {{ dashboard.date ? breadth.missing : '—' }}</small></section>
          </div>
          <section v-if="!dashboard.date" class="panel empty onboarding">
            <div class="empty-mark" aria-hidden="true">↻</div><div><h2>{{ loading ? t.checkCache : t.emptyTitle }}</h2><p>{{ t.emptyBody }}</p></div>
            <button type="button" class="button primary" :disabled="loading || updating" @click="update">{{ updating ? t.updating : t.update }}</button>
          </section>
          <section v-if="dashboard.markets.length" class="panel chart-panel">
            <div class="section-head"><h2>{{ t.chartIndex }}</h2><small>{{ t.marketDay }} {{ market?.date }}</small></div><Chart :markets="dashboard.markets" :dark="dark" :days="0" />
          </section>
          <section v-if="dashboard.quotes.length" class="panel">
            <div class="section-head"><h2>{{ t.popular }}</h2><button class="text-button" type="button" @click="go('stocks')">{{ t.seeAll }} →</button></div>
            <QuoteTable compact :rows="popular" :watchlist="dashboard.watchlist" :sort-key="popularSort.key" :desc="popularSort.desc" @select="selectStock" @toggle="toggleWatch" @sort="sort($event,true)" />
          </section>
        </template>
        <template v-else-if="view === 'stocks' || view === 'watch'">
          <section class="panel">
            <div v-if="view === 'stocks'" class="filters"><strong>{{ t.filters }}</strong>
              <label>{{ t.maxPE }} <input v-model.number="maxPE" type="number" min="0" step="any"></label>
              <label>{{ t.minYield }} <input v-model.number="minYield" type="number" min="0" step="any"></label>
              <button type="button" class="text-button" @click="maxPE = ''; minYield = ''; search = ''">{{ t.reset }}</button>
            </div>
            <QuoteTable v-if="rows.length" :rows="rows" :watchlist="dashboard.watchlist" :sort-key="sorted.key" :desc="sorted.desc" @select="selectStock" @toggle="toggleWatch" @sort="sort" />
            <p v-else-if="view === 'stocks' || !stale.length" class="empty">{{ view === 'watch' && !dashboard.watchlist.length ? t.watchEmpty : t.noMatches }}</p>
            <div v-for="code of view === 'watch' ? stale : []" :key="code" class="filters"><button class="code-link" type="button" @click="selectStock(code)">{{ code }}</button><small>{{ t.staleWatch }}</small><button type="button" class="text-button" @click="toggleWatch(code)">{{ t.watchRemove }}</button></div>
            <div v-if="list.length" class="pager"><span>{{ t.count(list.length) }}</span><button class="button" type="button" :disabled="page <= 1" @click="page--">{{ t.prev }}</button><span>{{ page }} / {{ pages }}</span><button class="button" type="button" :disabled="page >= pages" @click="page++">{{ t.next }}</button></div>
          </section>
        </template>
        <template v-else-if="view === 'detail'">
          <section v-if="latest" class="panel detail-summary"><div class="stock-price"><small>{{ t.close }}</small><strong>{{ format(latest.close) }}</strong><b :class="direction(latest.change)">{{ signed(latest.change) }} · {{ signed(latest.percent, '%') }}</b></div>
            <dl class="stock-grid"><div v-for="key in stockMetrics" :key="key"><dt>{{ t[key] }}</dt><dd>{{ format(latest[key],key === 'yield' ? '%' : '') }}</dd></div></dl>
          </section>
          <section v-if="symbol" class="panel chart-panel">
            <div class="section-head chart-head"><h2>{{ t.chartStock }}</h2><div class="chart-options">
              <button v-for="key in chartKeys" :key="key" class="button ma" :class="key" :aria-pressed="averages.includes(key)" type="button" @click="toggleAverage(key)">{{ key.toUpperCase() }}</button>
              <select v-model.number="days" :aria-label="t.chartRange"><option :value="0">{{ t.all }}</option><option v-for="n in ranges" :key="n" :value="n">{{ t.days(n) }}</option></select>
            </div></div>
            <p v-if="loadingHistory && !history.length" class="empty">{{ t.checkCache }}</p><Chart v-else :quotes="history" :dark="dark" :days="days" :averages="averages" />
            <p class="chart-note">{{ history.length ? t.points(history.length) : t.noHistory }} · {{ t.rawPrice }}</p>
          </section>
          <p v-else class="panel empty">{{ t.noDetail }}</p>
        </template>
        <section v-else-if="view === 'settings'" class="panel">
          <div class="setting-row"><h2>{{ t.theme }}</h2><div class="theme-options"><button v-for="option in themeOptions" :key="option" class="button" type="button" :aria-pressed="settings.theme === option" :disabled="saving || loading" @click="applySettings({ ...settings, theme:option })">{{ t[option] }}</button></div></div>
          <label class="setting-row"><div><strong>{{ t.auto }}</strong><p>{{ t.autoHint }}</p></div><input type="checkbox" :checked="settings.auto" :disabled="saving || loading" @change="applySettings({ ...settings, auto:($event.target as HTMLInputElement).checked })"></label>
          <div class="setting-row"><div><h2>{{ t.localData }}</h2><code>%LOCALAPPDATA%\TWStockMonitor</code></div></div>
          <div class="setting-row"><h2>{{ t.quit }}</h2><button class="button danger" type="button" @click="quit">{{ t.quit }}</button></div>
        </section>
        <section v-else class="panel about-panel">
          <h2>{{ t.product }} <small>v{{ version }}</small></h2><p>{{ t.notice }}</p><h3>{{ t.sources }}</h3>
          <p>{{ t.source }}／{{ t.provider }} · <a href="https://data.gov.tw/license" target="_blank" rel="noopener noreferrer">{{ t.openLicense }}</a></p>
          <ul><li v-for="source of sources" :key="source.id"><a :href="'https://data.gov.tw/dataset/' + source.id" target="_blank" rel="noopener noreferrer">{{ source.name }}</a> ({{ source.code }})</li></ul>
          <p>{{ t.noClosing }}</p><p><a href="https://www.tradingview.com/" target="_blank" rel="noopener noreferrer">{{ t.tradingView }}</a> · Apache-2.0</p>
        </section>
        <footer><span>{{ t.notice }}</span><a href="https://data.gov.tw/license" target="_blank" rel="noopener noreferrer">{{ t.source }} · {{ t.openLicense }}</a></footer>
      </main>
    </div>
  </div>
</template>
