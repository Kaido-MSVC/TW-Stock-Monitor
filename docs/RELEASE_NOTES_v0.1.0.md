# TW Stock Monitor v0.1.0

[English](#english)

## 繁體中文

TW Stock Monitor 是非官方的台股盤後行情與分析工具。可查看上市行情、加權指數與成交資訊，搜尋及篩選證券、管理自選股，或用日 K 線、成交量與 MA5／MA10／MA20 查看本機歷史。支援個股及自選股 CSV 匯出，離線時可讀取最近一次有效的快取。

### 正式支援範圍

- Windows 11 x64、單一使用者、本機 WebUI。已驗證 Edge 與 Firefox。
- 僅提供台股盤後行情與分析，不提供盤中即時行情。
- 互不信任的多個 Windows 帳戶共用同一主機的實機隔離驗證尚未完成，此環境暫不在正式支援範圍內。

### 安裝與使用

下載 Portable ZIP，核對 SHA-256 並完整解壓縮，再執行 `TWStockMonitor.exe`。使用程式開啟的瀏覽器分頁，按 **更新資料** 下載盤後行情。資料預設儲存於 `%LOCALAPPDATA%\TWStockMonitor`。使用完畢後，在 **設定 → 結束程式** 停止本機服務。

### 資料與授權

行情取自臺灣證券交易所 OpenAPI 的 `STOCK_DAY_ALL`、`BWIBBU_ALL` 與 `FMTQIK`，由金融監督管理委員會證券期貨局登錄，依政府資料開放授權條款－第 1 版提供。個股歷史自首次下載起累積，使用未還原股價。圖表與個股 CSV 最多讀取每個代號最近的 12,000 筆資料。技術指標僅供資訊參考。自有程式碼採 MIT，完整第三方聲明隨附。 [官方資料授權](https://data.gov.tw/license)

### 附件

- `TW-Stock-Monitor-0.1.0-x64-Portable.zip`
- `SHA256SUMS.txt`

## English

TW Stock Monitor is an unofficial tool for Taiwan market end-of-day quotes and analysis. View listed securities, TAIEX and market turnover, search and filter listings, manage a watchlist, and view locally collected candlesticks, volume, and MA5/10/20. Export stock history or watchlist data to CSV. The last valid cache remains available offline.

### Supported environment

- Windows 11 x64, one user, and a local WebUI. Edge and Firefox were verified.
- Taiwan market end-of-day quotes and analysis only. Intraday real-time quotes are unavailable.
- Isolation between mutually untrusted Windows accounts on a shared host has yet to be verified on a real multi-account system. Such deployments are outside the supported scope.

### Install and use

Download the Portable ZIP, check its SHA-256, extract it, and run `TWStockMonitor.exe`. Use the browser tab opened by the application and select **更新資料** (Refresh). The default data directory is `%LOCALAPPDATA%\TWStockMonitor`. To stop the local service, choose **設定 → 結束程式** (Settings → Quit).

### Data and licensing

The Taiwan Stock Exchange OpenAPI supplies the `STOCK_DAY_ALL`, `BWIBBU_ALL`, and `FMTQIK` datasets, catalogued by the Securities and Futures Bureau, Financial Supervisory Commission, under the Open Government Data License, version 1.0. Stock history accumulates after the first download and prices are unadjusted. Charts and stock CSV exports read up to the most recent 12,000 rows per symbol. Indicators are for information only. Project source is MIT-licensed and third-party notices are included. [Official data licence](https://data.gov.tw/en/license)

### Assets

- `TW-Stock-Monitor-0.1.0-x64-Portable.zip`
- `SHA256SUMS.txt`
