# TW Stock Monitor v0.2.0

[繁體中文 README](README.md)

An unofficial tool for Taiwan Stock Exchange end-of-day market data and analysis. Quotes may be delayed. Indicators are for information only and do not constitute investment advice.

![TW Stock Monitor market overview](WebUI.png)

The screenshot shows 2026 market turnover and listed securities trading data from Taiwan Stock Exchange and the Securities and Futures Bureau, Financial Supervisory Commission. [Open Government Data License, version 1.0](https://data.gov.tw/en/license)

## System requirements and support scope

- **Windows 11 x64, one user, and a local WebUI.** Version 0.2.0 was verified in Microsoft Edge. The initial refresh needs an internet connection. The application serves its bundled frontend locally.
- **Taiwan market end-of-day quotes and analysis only.** Intraday real-time quotes are unavailable.
- Isolation between mutually untrusted Windows accounts on a shared host has yet to be verified on a real multi-account system. Such deployments are outside the supported scope.

## Getting started

1. Extract the Portable ZIP and run `TWStockMonitor.exe`. Use the tab it opens in your default browser. If it cannot open a browser, open the launch URL printed in the console. Keep that URL private.
2. Select **更新資料** (Refresh) to download the latest available market data. The dashboard shows the trading date and local download time separately. The last valid cache remains available offline.
3. Select a symbol in the listings or watchlist, or enter a listed symbol on the stock analysis page. Select **加權指數** in the sidebar for TAIEX history. Both views offer daily, weekly, and monthly candlesticks, volume, one-, three- and six-month ranges, one year, and custom dates. Daily stock charts retain MA5/10/20 and the existing CSV exports remain available.
4. Select **重新整理** (Refresh) on the history panel for recent end-of-day data. To fill older months, expand **匯入官方 CSV 與管理快取** (Import official CSV and manage cache), download the report files from TWSE under the applicable terms, and select those files. Index OHLC and market volume are separate reports. Clearing the history cache removes imported data and the additional index cache for the current instrument.
5. Open **設定** (Settings) to choose a theme, enable the daily update, or select **結束程式** (Quit). Ctrl+C in the program console also stops the service. Closing the browser tab leaves the service running.

The default database location is `%LOCALAPPDATA%\TWStockMonitor`. Extracting the ZIP elsewhere does not change that location. Only one instance can open a given data directory at a time.

## Data and limitations

- Listings, valuation ratios, and TAIEX market data come from Taiwan Stock Exchange OpenAPI, catalogued by the Securities and Futures Bureau, Financial Supervisory Commission. The Open Government Data License, version 1.0, applies. [Official licence](https://data.gov.tw/en/license)
- OpenAPI provides the latest trading day for stocks and the latest month for index OHLC. Range queries use local downloads and imports. The official reports start on 2010-01-04 for stocks and 1999-01-05 for TAIEX. [TWSE stock reports](https://www.twse.com.tw/zh/trading/historical/stock-day.html) · [TWSE index reports](https://www.twse.com.tw/zh/indices/taiex/mi-5min-hist.html)
- Stock prices are unadjusted for corporate actions. Weekly and monthly candles use Monday-based weeks and calendar months, respectively, and aggregate only the trading dates present in the selected range. Missing sessions and missing OHLC values are left as gaps. TAIEX volume represents market-wide shares traded. Stock CSV exports read up to the most recent 12,000 local OpenAPI rows per symbol.
- Weekly and monthly candles show an incomplete-period label when the selected range cuts through the period or the period is still open. TAIEX keeps the close from the same full OHLC report. For close-only data, the official daily market snapshot takes priority over the imported turnover report.
- Valuations join by trading date. Missing or unavailable values are blank. The watchlist export identifies the date on each row. Use Excel's text import and select the Text type for the symbol column to retain leading zeroes.
- Automatic updates are off by default. When enabled, the running application attempts one weekday refresh after 17:00 Taipei time. Manual refresh remains available.

Project source is MIT-licensed. See `THIRD_PARTY_NOTICES.txt`, `licenses/`, and `DATA_LICENSE.txt` for third-party notices and data licensing.

Charts use TradingView Lightweight Charts™, Copyright (с) 2025 TradingView, Inc. [TradingView](https://www.tradingview.com/)

## Build from source

Install Go 1.27.4, Node.js 26.14.0, npm 12.2.3, and x64 MinGW `windres`. From the source root, run `.\scripts\build.ps1` and `.\scripts\package.ps1`. See `BUILD.md` in the source tree for development and test commands.

