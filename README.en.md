# TW Stock Monitor v0.1.0

[繁體中文 README](README.md)

An unofficial tool for Taiwan Stock Exchange end-of-day market data and analysis. Quotes may be delayed. Indicators are for information only and do not constitute investment advice.

![TW Stock Monitor market overview](WebUI.png)

The screenshot shows 2026 market turnover and listed securities trading data from Taiwan Stock Exchange and the Securities and Futures Bureau, Financial Supervisory Commission. [Open Government Data License, version 1.0](https://data.gov.tw/en/license)

## System requirements and support scope

- **Windows 11 x64, one user, and a local WebUI.** Edge and Firefox were verified. The initial refresh needs an internet connection. The application serves its bundled frontend locally.
- **Taiwan market end-of-day quotes and analysis only.** Intraday real-time quotes are unavailable.
- Isolation between mutually untrusted Windows accounts on a shared host has yet to be verified on a real multi-account system. Such deployments are outside the supported scope.

## Getting started

1. Extract the Portable ZIP and run `TWStockMonitor.exe`. Use the tab it opens in your default browser. If it cannot open a browser, open the launch URL printed in the console. Keep that URL private.
2. Select **更新資料** (Refresh) to download the latest available market data. The dashboard shows the trading date and local download time separately. The last valid cache remains available offline.
3. Search by symbol or name. Select a listing for candlesticks, volume, and MA5/10/20. Add symbols to the watchlist and export stock history or the latest watchlist quotes to CSV.
4. Open **設定** (Settings) to choose a theme, enable the daily update, or select **結束程式** (Quit). Ctrl+C in the program console also stops the service. Closing the browser tab leaves the service running.

The default database location is `%LOCALAPPDATA%\TWStockMonitor`. Extracting the ZIP elsewhere does not change that location. Only one instance can open a given data directory at a time.

## Data and limitations

- Listings, valuation ratios, and TAIEX market data come from Taiwan Stock Exchange OpenAPI, catalogued by the Securities and Futures Bureau, Financial Supervisory Commission. The Open Government Data License, version 1.0, applies. [Official licence](https://data.gov.tw/en/license)
- Stock history accumulates from downloads on this device. Prices are unadjusted, and missed trading days can leave gaps. The release covers listed end-of-day data. OTC, emerging stocks, and real-time quotes are outside its scope.
- Stock charts and stock CSV exports read the most recent 12,000 local rows per symbol. The full local database continues to accumulate data.
- Valuations join by trading date. Missing or unavailable values are blank. The watchlist export identifies the date on each row. Use Excel's text import and select the Text type for the symbol column to retain leading zeroes.
- Automatic updates are off by default. When enabled, the running application attempts one weekday refresh after 17:00 Taipei time. Manual refresh remains available.

Project source is MIT-licensed. See `THIRD_PARTY_NOTICES.txt`, `licenses/`, and `DATA_LICENSE.txt` for third-party notices and data licensing.

Charts use TradingView Lightweight Charts™, Copyright (с) 2025 TradingView, Inc. [TradingView](https://www.tradingview.com/)

## Build from source

Install Go 1.27.4, Node.js 26.13.1, npm 11.20.0, and x64 MinGW `windres`. From the source root, run `.\scripts\build.ps1` and `.\scripts\package.ps1`. See `BUILD.md` in the source tree for development and test commands.

