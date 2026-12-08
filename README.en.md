# TW Stock Monitor v1.1.0

[繁體中文 README](README.md)

[Download the latest stable release](https://github.com/Kaido-MSVC/TW-Stock-Monitor/releases/latest)

An unofficial tool for end-of-day quotes and analysis for TWSE-listed and TPEx-listed stocks and ETFs. Quotes may be delayed. The data and indicators do not constitute investment advice.

![TW Stock Monitor market overview in v0.2.0](WebUI.png)

The screenshot shows 2026 market turnover and listed securities trading data from Taiwan Stock Exchange and the Securities and Futures Bureau, Financial Supervisory Commission. [Open Government Data License, version 1.0](https://data.gov.tw/en/license)

## System requirements and support scope

- **Windows 11 x64, one user, and a local WebUI.** The initial refresh needs an internet connection. The application serves its bundled frontend locally.
- **Taiwan market end-of-day quotes and analysis only.** Intraday real-time quotes are unavailable.
- Isolation between mutually untrusted Windows accounts on a shared host has yet to be verified on a real multi-account system. Such deployments are outside the supported scope.

## Getting started

1. Extract the Portable ZIP and run `TWStockMonitor.exe`. Use the tab it opens in your default browser. If it cannot open a browser, open the launch URL printed in the console. Keep that URL private.
2. Select **更新資料** (Refresh) for the latest end-of-day data. The dashboard has separate trading dates and download times for TWSE and TPEx, with volume, gain and loss rankings. The last valid cache remains available offline.
3. Search by symbol or name, select a watchlist item, or enter a symbol on the stock analysis page. Select **加權指數** in the sidebar for TAIEX history. Both views offer daily, weekly and monthly candlesticks, volume and custom dates. Daily stock charts offer technical indicators and a shared-date comparison. Stock and watchlist CSV exports include source attribution.
4. Select **更新公開資料** (Update public data) to download company profiles, monthly revenue and ex-dividend/ex-rights notices. The TPEx dashboard also offers the TPEx index and institutional net trading amounts.
5. For older TWSE history, expand **匯入官方 CSV 與管理快取** (Import official CSV and manage cache), download monthly report files under their applicable terms, and import the files. Clearing the history cache removes imported data and the additional index cache for the selected instrument.
6. Open **設定** (Settings) to choose a theme, enable the daily update, or select **結束程式** (Quit). Ctrl+C in the program console also stops the service. Closing the browser tab leaves the service running.

The default database location is `%LOCALAPPDATA%\TWStockMonitor`. Extracting the ZIP elsewhere does not change that location. Only one instance can open a given data directory at a time.

## Data and limitations

- The Taiwan Stock Exchange and Taipei Exchange OpenAPIs supply the data, catalogued by the Securities and Futures Bureau, Financial Supervisory Commission. See `DATA_LICENSE.txt` for attribution and dataset endpoints. [Open Government Data License, version 1.0](https://data.gov.tw/en/license)
- OpenAPI provides the latest trading day for stocks and the latest month for TAIEX OHLC. TPEx coverage includes four-digit securities and ETF/ETN symbols beginning with 00. TPEx history accumulates through refreshes. TWSE range support starts on 2010-01-04 for stocks and 1999-01-05 for TAIEX. [TWSE stock reports](https://www.twse.com.tw/zh/trading/historical/stock-day.html) · [TWSE index reports](https://www.twse.com.tw/zh/indices/taiex/mi-5min-hist.html)
- Monthly revenue covers the published month, prior month and same month a year ago, with up to 24 locally collected reporting periods. Corporate actions come from the official notice feeds. The TPEx institutional view shows market-wide totals. The TWSE dashboard links to the exchange's official institutional report.
- Stock prices are unadjusted for corporate actions. Weekly and monthly candles use Monday-based weeks and calendar months, respectively, and aggregate only the trading dates present in the selected range. Missing sessions and missing OHLC values are left as gaps. TAIEX volume represents market-wide shares traded. Stock CSV exports read up to the most recent 12,000 local OpenAPI rows per symbol.
- Weekly and monthly candles show an incomplete-period label when the selected range cuts through the period or the period is still open. TAIEX keeps the close from the same full OHLC report. For close-only data, the official daily market snapshot takes priority over the imported turnover report.
- Valuations join by trading date. Missing or unavailable values are blank. The watchlist export identifies the date on each row. Use Excel's text import and select the Text type for the symbol column to retain leading zeroes.
- Automatic updates are off by default. When enabled, the running application attempts one weekday refresh after 17:00 Taipei time. Manual refresh remains available.

## Indicators and performance

- Daily stock charts offer MA 5/10/20/60/120/240, EMA, MACD, RSI, KD, Bollinger Bands, ATR, Williams %R and OBV. EMA starts with a simple average. RSI and ATR use Wilder smoothing. KD starts at 50, Bollinger Bands use population standard deviation and OBV starts at zero.
- The calculations can warm up on locally cached observations before the visible range. Missing values or insufficient observations produce gaps.
- Performance uses unadjusted prices. Range return uses the first and last valid closes. Maximum drawdown uses closing prices relative to the running peak. Two-symbol comparison uses dates with valid closes for both symbols.

Project source is MIT-licensed. See `THIRD_PARTY_NOTICES.txt`, `licenses/`, and `DATA_LICENSE.txt` for third-party notices and data licensing.

Charts use TradingView Lightweight Charts™, Copyright (с) 2025 TradingView, Inc. [TradingView](https://www.tradingview.com/)

## Build from source

Install Go 1.27.4, Node.js 26.14.0, pnpm 12.26.0, and x64 MinGW `windres`. From the source root, run `.\scripts\build.ps1` and `.\scripts\package.ps1`. See `BUILD.md` in the source tree for development and test commands.

