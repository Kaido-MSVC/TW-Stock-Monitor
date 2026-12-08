import assert from 'node:assert/strict'
import { spawn, spawnSync } from 'node:child_process'
import { mkdtemp, mkdir, readFile, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { resolve, join } from 'node:path'
import { performance } from 'node:perf_hooks'
import { once } from 'node:events'
import { chromium, firefox } from 'playwright'

const exe = resolve(process.argv[2] ?? 'build/TWStockMonitor.exe')
const output = resolve(process.argv[3] ?? 'build/browser-test')
const expectedVersion = JSON.parse(await readFile(new URL('../package.json', import.meta.url), 'utf8')).version
await mkdir(output, { recursive: true })
const dataDir = await mkdtemp(join(tmpdir(), 'twstock-accept-'))
const windir = process.env.SystemRoot
if (!windir) throw new Error('Windows SystemRoot is required')
const baseEnv = { SystemRoot: windir, WINDIR: windir, PATH: join(windir,'System32'), TEMP: tmpdir(), TMP: tmpdir() }
const flags = ['-no-browser','-port','0','-data-dir',dataDir]
const processes = new Set()
const metrics = {}
const useFirefox = process.argv[4] === 'firefox'
function close(child) { return child.exitCode === null ? once(child,'exit') : Promise.resolve([child.exitCode]) }
async function start(extraEnv = {}) {
  const started = performance.now()
  const child = spawn(exe,flags,{ env:{ ...baseEnv,...extraEnv }, windowsHide:true })
  processes.add(child)
  let log = ''
  child.stderr.setEncoding('utf8').on('data',text => { log += text })
  child.stdout.setEncoding('utf8')
  const address = await new Promise((resolve,reject) => {
    const timer = setTimeout(() => reject(new Error('EXE did not provide a loopback address: ' + log)),10000)
    child.once('error',error => { clearTimeout(timer); reject(error) })
    child.once('exit',code => { clearTimeout(timer); reject(new Error('EXE exited: ' + code + ' ' + log)) })
    child.stdout.once('data',text => { clearTimeout(timer); resolve(text.trim()) })
  })
  const launch = new URL(address)
  const token = new URLSearchParams(launch.hash.slice(1)).get('session')
  if (!token || !/^[0-9a-f]{64}$/.test(token)) throw new Error('Missing EXE session credential')
  return { address, origin:launch.origin, auth:{ Authorization:'Bearer '+token }, child, startMs:performance.now() - started }
}
function count(selector,n,page) {
  return page.waitForFunction(([selector,n]) => document.querySelectorAll(selector).length === n,[selector,n])
}
async function open(page,address) {
  const start = performance.now()
  await page.goto(address)
  await page.locator('.sidebar-foot').getByText('v' + expectedVersion, {exact:true}).waitFor({ state:'attached' })
  assert.equal(new URL(page.url()).hash,'')
  return performance.now() - start
}
function procBytes(pid) {
  const cmd = 'Get-Process -Id ' + pid + ' | Select-Object WorkingSet64,PrivateMemorySize64 | ConvertTo-Json -Compress'
  const result = spawnSync('powershell.exe',['-NoProfile','-Command',cmd],{ encoding:'utf8',windowsHide:true })
  assert.equal(result.status,0,result.stderr)
  return JSON.parse(result.stdout)
}
async function rendererBytes(session) {
  const {processInfo} = await session.send('SystemInfo.getProcessInfo')
  const renderers = processInfo.filter(p => p.type === 'renderer')
  return renderers.reduce((sum,p) => {
    try { return sum + procBytes(p.id).PrivateMemorySize64 }
    catch { return sum } // An idle renderer may exit between the two samples.
  },0)
}
async function stop(page,child) {
  await page.locator('nav').getByRole('button',{ name:'設定' }).click()
  page.once('dialog',dialog => dialog.accept())
  await page.getByRole('button',{ name:'結束程式' }).click()
  await page.getByText('程式已結束，可以關閉此分頁。').waitFor()
  const [code] = await close(child)
  assert.equal(code,0)
}
const browser = useFirefox ? await firefox.launch() : await chromium.launch({channel:'msedge',headless:true})
try {
  const context = await browser.newContext({ viewport:{width:1440,height:960}, deviceScaleFactor:2, acceptDownloads:true, colorScheme:'light' })
  const external = []
  let injectedRequests = 0
  await context.route('**/*',route => {
    const url = route.request().url()
    if (url.startsWith('http://127.0.0.1:')) return route.continue()
    const host = new URL(url).hostname
    if (host === 'local.adguard.org') injectedRequests++
    else external.push(host)
    return route.abort()
  })
  const page = await context.newPage()
  const cdp = useFirefox ? undefined : await context.newCDPSession(page)
  const browserCDP = useFirefox ? undefined : await browser.newBrowserCDPSession()
  await cdp?.send('Performance.enable')
  async function heap() {
    if (!cdp) return undefined
    await cdp.send('HeapProfiler.collectGarbage')
    const {metrics} = await cdp.send('Performance.getMetrics')
    return Object.fromEntries(metrics.filter(m => ['JSHeapUsedSize','Nodes','Documents'].includes(m.name)).map(m => [m.name,m.value]))
  }
  metrics.blankTab = await heap()
  if (browserCDP) metrics.blankRendererPrivateBytes = await rendererBytes(browserCDP)
  const uncaught = []
  page.on('pageerror',error => uncaught.push(error.message))

  const first = await start()
  metrics.exeStartupMs = first.startMs
  metrics.firstWebUIMs = await open(page,first.address)
  metrics.backendIdle = procBytes(first.child.pid)
  await page.getByText('尚無本機行情').waitFor()
  assert.equal((await page.request.get(first.origin + '/api/session')).status(),401)
  assert.equal((await page.request.get(first.origin + '/monitor.sqlite')).status(),404)
  await page.reload()
  await page.locator('.sidebar-foot').getByText('v' + expectedVersion, {exact:true}).waitFor()
  await page.keyboard.press('Tab')
  assert.equal(await page.evaluate(() => document.activeElement.className), 'skip-link')
  await page.keyboard.press('Enter')
  assert.equal(await page.evaluate(() => document.activeElement.id), 'main-content')
  await page.screenshot({path:join(output,'first-launch.png')})
  const lock = spawnSync(exe,flags,{ env:baseEnv,encoding:'utf8',windowsHide:true,timeout:3000 })
  assert.equal(lock.status,1)
  assert.equal(lock.signal,null)
  assert.match(lock.stderr,/無法鎖定資料目錄/)
  const otherDir = await mkdtemp(join(tmpdir(),'twstock-port-'))
  const conflict = spawnSync(exe,['-no-browser','-port',new URL(first.address).port,'-data-dir',otherDir],{ env:baseEnv,encoding:'utf8',windowsHide:true,timeout:3000 })
  assert.equal(conflict.status,1)
  assert.equal(conflict.signal,null)
  assert.match(conflict.stderr,/無法啟用本機連接埠/)

  const update = page.waitForResponse(r => r.url().endsWith('/api/update'))
  await page.getByRole('banner').getByRole('button',{name:'更新資料'}).click()
  assert.equal((await update).status(),200)
  await page.getByText('行情已更新。').waitFor()
  await page.locator('.market-chart canvas').first().waitFor()
  const apiStart = performance.now()
  const full = await page.request.get(first.origin + '/api/dashboard',{headers:first.auth})
  assert.equal(full.status(),200)
  const dash = await full.json()
  metrics.marketReadMs = performance.now() - apiStart
  metrics.totalQuotes = dash.quotes.length
  metrics.tradingDate = dash.date
  assert.ok(dash.quotes.length > 1000)
  const stock = dash.quotes.find(q => q.code === '2330')
  const fund = dash.quotes.find(q => q.code === '0050')
  const mixed = dash.quotes.find(q => /^\d+[A-Z]/.test(q.code))
  const otc = dash.quotes.find(q => q.exchange === 'otc' && q.close != null && q.pe != null)
  assert.ok(otc && dash.otc.date && dash.otc.downloaded)
  metrics.otcQuotes = dash.quotes.filter(q => q.exchange === 'otc').length
  assert.ok(stock && fund && mixed)
  assert.ok(stock.pe != null && stock.pb != null)
  assert.ok(fund.pe === null && fund.pb === null && fund.yield === null)
  assert.match(dash.date,/^\d{4}-\d\d-\d\d$/)
  assert.equal(await page.locator('.download-time time').getAttribute('datetime'),dash.update.downloaded)
  assert.notEqual(dash.date,dash.downloaded)
  assert.ok(dash.markets.at(-1)?.date)
  await page.screenshot({path:join(output,'market-light.png'),fullPage:true})
  await page.getByRole('group',{name:'市場',exact:true}).getByRole('button',{name:'上櫃',exact:true}).click()
  const marketPanel = page.locator('.reference-panel')
  await marketPanel.getByRole('button',{name:'更新公開資料'}).click()
  await marketPanel.getByText('外資及陸資合計',{exact:true}).waitFor()
  await marketPanel.getByText('櫃買指數',{exact:true}).waitFor()
  await page.getByRole('button',{name:'跌幅',exact:true}).click()
  await page.locator('th[aria-sort=ascending]').getByText('漲跌幅').waitFor()
  await page.screenshot({path:join(output,'otc-market.png'),fullPage:true})
  const lookup = page.getByRole('searchbox')
  await lookup.fill(otc.code)
  await page.getByRole('button',{name:otc.code,exact:true}).click()
  await page.locator('.chart-canvas canvas').first().waitFor()
  await page.locator('.reference-panel').getByRole('button',{name:'更新公開資料'}).click()
  await page.locator('.reference-panel').getByText('公司名稱',{exact:true}).waitFor()
  await page.locator('.reference-panel').getByText('月營收',{exact:false}).first().click()
  const searchStart = performance.now()
  await lookup.fill(stock.name)
  await page.getByRole('button',{name:stock.code,exact:true}).waitFor()
  metrics.searchMs = performance.now()-searchStart
  assert.equal(await page.locator('tbody tr').count(),1)
  await lookup.fill(fund.code)
  await page.getByRole('button',{name:fund.code,exact:true}).waitFor()
  assert.deepEqual((await page.locator('tbody tr td').allTextContents()).slice(-3),['—','—','—'])
  await lookup.fill(mixed.code.toLowerCase())
  await page.getByRole('button',{name:mixed.code,exact:true}).waitFor()
  await lookup.fill('')
  await count('tbody tr',25,page)
  const sortStart = performance.now()
  await page.getByRole('columnheader',{name:'收盤'}).getByRole('button').click()
  await page.locator('th[aria-sort=descending]').waitFor()
  metrics.sortMs = performance.now()-sortStart
  await page.getByRole('button',{name:'下一頁'}).click()
  await page.getByText(/^2 \/ /).waitFor()
  await page.getByRole('spinbutton',{name:'最高本益比'}).fill('1')
  await count('tbody tr',Math.min(25,dash.quotes.filter(q => q.pe > 0 && q.pe <= 1).length),page)
  await page.getByRole('button',{name:'清除條件'}).click()
  await lookup.fill(stock.code)
  await page.getByRole('button',{name:'加入自選股 '+stock.code}).click()
  await page.getByRole('button',{name:'移除自選股 '+stock.code}).waitFor()
  await page.getByRole('button',{name:stock.code,exact:true}).click()
  await page.locator('.chart-canvas canvas').first().waitFor()
  await page.locator('.page-heading').getByText('未還原股價',{exact:false}).waitFor()
  await page.locator('.reference-panel').getByRole('button',{name:'更新公開資料'}).click()
  await page.locator('.reference-panel').getByText('公司名稱',{exact:true}).waitFor()
  await page.getByText('目前只有一筆完整的日 K 線。',{exact:false}).waitFor()
  const officialCSV = process.env.TWSTOCK_OFFICIAL_CSV
  if (officialCSV) {
    await page.getByText('匯入官方 CSV 與管理快取').click()
    await page.locator('input[type=file]').setInputFiles(join(officialCSV,'official-stock.csv'))
    await page.getByText(/已匯入 21 筆/).waitFor()
    const november = '?start=2026-11-01&end=2026-11-30'
    const imported = await page.request.get(first.origin + '/api/analysis/2330' + november,{headers:first.auth})
    assert.equal(imported.status(),200)
    assert.deepEqual((await imported.json()).bars.at(-1),{
      date:'2026-11-30',open:2225,high:2295,low:2205,close:2280,volume:67300182,
    })
    await page.getByRole('combobox',{name:'歷史期間'}).selectOption('custom')
    await page.getByLabel('起日').fill('2026-11-02')
    await page.getByLabel('迄日').fill('2026-11-30')
    await page.getByRole('button',{name:'查詢',exact:true}).click()
    await page.getByText(/21 根 K 線/).waitFor()
    await page.getByRole('button',{name:'週 K',exact:true}).click()
    await page.getByText(/5 根 K 線/).waitFor()
    await page.locator('.chart-legend').getByText('未完整週期',{exact:true}).waitFor()
    await page.getByText(/週 K 以週一至週日分組/).waitFor()
    await page.getByRole('button',{name:'月 K',exact:true}).click()
    await page.getByText(/1 根 K 線/).waitFor()
    await page.locator('.chart-legend').getByText('未完整週期',{exact:true}).waitFor()
    await page.getByText(/月 K 依曆月分組/).waitFor()
    await page.getByRole('button',{name:'日 K',exact:true}).click()
    await page.getByText(/21 根 K 線/).waitFor()
  }
  const download = page.waitForEvent('download')
  await page.getByRole('button',{name:'匯出 CSV'}).click()
  const csv = await readFile(await (await download).path(),'utf8')
  assert.ok(csv.startsWith('\ufeff') && csv.includes(stock.name) && csv.includes('https://data.gov.tw/license'))
  await page.getByRole('link',{name:'TradingView Lightweight Charts™'}).waitFor()
  await page.getByRole('button',{name:/主題/}).click()
  await page.waitForFunction(() => document.documentElement.dataset.theme === 'light')
  await page.getByRole('button',{name:/主題/}).click()
  await page.locator('.v-application.v-theme--dark').waitFor()
  assert.equal(await page.locator('h1').evaluate(node => getComputedStyle(node).color), 'rgb(230, 235, 250)')
  await page.screenshot({path:join(output,'stock-dark.png'),fullPage:true})
  await page.setViewportSize({width:390,height:844})
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
  const chartCell = page.locator('.chart-canvas table td').first()
  assert.equal(await chartCell.evaluate(td => getComputedStyle(td).padding), '0px')
  await page.screenshot({path:join(output,'stock-mobile.png'),fullPage:true})
  await page.setViewportSize({width:1440,height:960})
  await page.locator('nav').getByRole('button',{name:'加權指數',exact:true}).click()
  await page.getByRole('button',{name:'重新整理'}).click()
  await page.getByText('已更新盤後行情。').waitFor()
  await page.locator('.chart-legend').getByText(/市場成交股數 [0-9]/).waitFor()
  if (officialCSV) {
    await page.getByText('匯入官方 CSV 與管理快取').click()
    await page.locator('input[type=file]').setInputFiles(['official-index.csv','official-volume.csv'].map(n=>join(officialCSV,n)))
    await page.getByText(/已匯入 42 筆/).waitFor()
    const imported = await page.request.get(first.origin + '/api/analysis/TAIEX?start=2026-11-01&end=2026-11-30',{headers:first.auth})
    assert.equal(imported.status(),200)
    assert.deepEqual((await imported.json()).bars.at(-1),{
      date:'2026-11-30',open:39904.07,high:41208.27,low:39904.07,close:41119.55,volume:12258192143,
    })
  }
  await page.evaluate(() => scrollTo(0,0))
  await page.screenshot({path:join(output,'index-dark.png'),fullPage:true})
  metrics.dashboardTab = await heap()
  if (browserCDP) metrics.dashboardRendererPrivateBytes = await rendererBytes(browserCDP)
  await stop(page,first.child)

  const second = await start({ HTTPS_PROXY:'http://127.0.0.1:1' })
  assert.equal((await page.request.get(second.origin + '/api/dashboard',{headers:first.auth})).status(),401)
  await open(page,second.address)
  await page.locator('.market-chart canvas').first().waitFor()
  const cachedReference = await page.request.get(second.origin + '/api/reference/otc/' + otc.code,{headers:second.auth})
  assert.equal(cachedReference.status(),200)
  const reference = await cachedReference.json()
  assert.ok(reference.feeds[0].rows[0]?.name && reference.feeds[1].rows[0]?.date)
  await page.locator('nav').getByRole('button',{name:'自選股票'}).click()
  await page.getByRole('button',{name:stock.code,exact:true}).waitFor()
  const watchDownload = page.waitForEvent('download')
  await page.getByRole('button',{name:'匯出 CSV'}).click()
  const watchCSV = await readFile(await (await watchDownload).path(),'utf8')
  assert.ok(watchCSV.includes(stock.name))
  const otcCSV = await page.request.get(second.origin + '/api/export/stock?code=' + otc.code,{headers:second.auth})
  assert.equal(otcCSV.status(),200)
  assert.match(await otcCSV.text(),/證券櫃檯買賣中心/)
  const offline = page.waitForResponse(r => r.url().endsWith('/api/update'))
  await page.getByRole('button',{name:'更新資料'}).click()
  assert.equal((await offline).status(),502)
  await page.getByRole('alert').filter({hasText:'保留原有快取'}).waitFor()
  await page.locator('nav').getByRole('button',{name:'加權指數',exact:true}).click()
  await page.getByRole('button',{name:'重新整理'}).click()
  await page.getByText('離線／來源異常 ·',{exact:true}).waitFor()
  await page.locator('.chart-canvas canvas').first().waitFor()
  await page.screenshot({path:join(output,'index-offline.png'),fullPage:true})
  await page.getByText('匯入官方 CSV 與管理快取').click()
  page.once('dialog',dialog=>dialog.dismiss())
  await page.getByRole('button',{name:'清除歷史快取'}).click()
  await page.locator('.chart-canvas canvas').first().waitFor()
  page.once('dialog',dialog=>dialog.accept())
  await page.getByRole('button',{name:'清除歷史快取'}).click()
  await page.getByText('已清除這個標的的額外歷史快取。').waitFor()
  await page.getByRole('button',{name:'清除歷史快取'}).isDisabled().then(assert.ok)
  await page.locator('nav').getByRole('button',{name:'自選股票'}).click()
  await page.getByRole('button',{name:'移除自選股 '+stock.code}).click()
  await page.getByText('尚無自選股票。',{exact:false}).waitFor()

  const synthetic = Array.from({length:2500},(_,i) => {
    const date = new Date(Date.parse(dash.date) - (2499-i)*86400000).toISOString().slice(0,10)
    const price = 20 + i / 100 + Math.sin(i/12)*6
    return {...stock,date,open:price-0.4,high:price+1,low:price-1,close:price,volume:20000+i,ma5:price-1,ma10:price-2,ma20:price-3}
  })
  await page.route(/\/api\/analysis\/[^/]+\?/,route => route.fulfill({json:{bars:synthetic,snapshotUpdated:'',indexUpdated:'',imported:'',hasExtra:false,offline:false}}))
  const detail = async code => {
    await lookup.fill(code)
    await page.getByRole('button',{name:code,exact:true}).click()
    await page.locator('.chart-canvas canvas').first().waitFor()
  }
  await page.locator('nav').getByRole('button',{name:'上市櫃股票'}).click()
  const chartStart = performance.now()
  await detail(stock.code)
  await page.getByRole('combobox',{name:'歷史期間'}).selectOption('all')
  await page.getByText('2500 根 K 線',{exact:false}).waitFor()
  metrics.chart2500RenderMs = performance.now() - chartStart
  await page.getByRole('combobox',{name:'歷史期間'}).selectOption('6')
  const canvas = await page.locator('.chart-canvas').boundingBox()
  assert.ok(canvas)
  await page.mouse.move(canvas.x+canvas.width/2,canvas.y+100)
  await page.mouse.wheel(0,-450)
  await page.mouse.down()
  await page.mouse.move(canvas.x+canvas.width/2+160,canvas.y+100,{steps:7})
  await page.mouse.up()
  await page.locator('.chart-legend b').waitFor()
  await page.getByRole('combobox',{name:'技術指標'}).selectOption('macd')
  await page.getByRole('spinbutton',{name:'快線'}).fill('10')
  await page.locator('.chart-canvas.with-indicator canvas').first().waitFor()
  await page.locator('.chart-legend').getByText('DIF',{exact:false}).waitFor()
  await page.getByRole('button',{name:'MA240',exact:true}).click()
  await page.locator('.chart-legend').getByText('MA240',{exact:false}).waitFor()
  await page.getByText('比較歷史績效',{exact:true}).click()
  await page.getByRole('textbox',{name:'比較代號'}).fill(fund.code)
  await page.getByRole('button',{name:'比較',exact:true}).click()
  await page.locator('.history-import [role=status]').getByText(fund.code,{exact:false}).waitFor()
  await page.screenshot({path:join(output,'technical-indicators.png'),fullPage:true})
  await page.setViewportSize({width:420,height:860})
  await page.waitForFunction(() => document.documentElement.scrollWidth === window.innerWidth)
  assert.equal(await page.evaluate(() => devicePixelRatio),2)
  await page.screenshot({path:join(output,'technical-narrow-dpr2.png'),fullPage:true})
  await page.setViewportSize({width:1440,height:960})
  for (const key of ['MA5','MA10','MA20']) {
    const control = page.getByRole('button',{name:key})
    await control.click()
    assert.equal(await control.getAttribute('aria-pressed'),'false')
  }
  metrics.chartBeforeSwitch = await heap()
  for (let i = 0; i < 12; i++) await detail(i % 2 ? stock.code : fund.code)
  metrics.chartAfter12Switches = await heap()
  await stop(page,second.child)
  assert.deepEqual(external,[])
  assert.deepEqual(uncaught,[])
  metrics.blockedHostInjectedRequests = injectedRequests
  metrics.browser = browser.version()
  await writeFile(join(output,'metrics.json'),JSON.stringify(metrics,null,2)+'\n')
  console.log(JSON.stringify({status:'pass',metrics},null,2))
} finally {
  for (const child of processes) if (child.exitCode === null) child.kill()
  await browser.close()
}
