# TW Stock Monitor v1.0.0

[English](#english)

## 繁體中文

- 盤後行情擴充至上櫃股票與 ETF／ETN。上市與上櫃各自顯示交易日及下載時間。市場總覽加入成交量、漲幅及跌幅排行，以及櫃買指數和上櫃市場三大法人買賣超。
- 個股日 K 支援 MA5／10／20／60／120／240、EMA、MACD、RSI、KD、布林通道、ATR、Williams %R 與 OBV。歷史分析提供區間報酬、最高價、最低價、最大收盤回撤及兩個標的在共同交易日的績效比較。
- 新增上市櫃公司基本資料、月營收與除權息預告。上櫃歷史行情及較早的營收資料隨更新逐步累積。上市法人買賣超可從市場總覽開啟證交所官方報表。

適用於 Windows 11 x64 單一使用者的本機 WebUI。下載 Portable ZIP，依 `SHA256SUMS.txt` 核對後解壓縮，再執行 `TWStockMonitor.exe`。ZIP 隨附 MIT、第三方授權及官方資料顯名聲明。行情可能延遲，績效使用未還原權息的價格，內容不構成投資建議。

本版通過本機人工驗收，主要瀏覽器流程以 Microsoft Edge 驗證。互不信任的多個 Windows 帳戶共用主機的隔離，以及預設瀏覽器關聯交付仍待實機驗證。外部官方歷史 CSV 樣本的選用驗證流程未執行。

## English

- Adds TPEx end-of-day quotes for stocks and ETFs/ETNs, with separate trading dates and download times for both exchanges. The dashboard adds volume, gain and loss rankings, the TPEx index, and market-wide TPEx institutional net trading.
- Daily stock charts support MA 5/10/20/60/120/240, EMA, MACD, RSI, KD, Bollinger Bands, ATR, Williams %R and OBV. Historical analysis includes range returns, highs and lows, maximum closing drawdown, and comparisons on shared trading dates.
- Adds TWSE and TPEx company profiles, monthly revenue and ex-dividend/ex-rights notices. TPEx price history and older revenue reports accumulate through local refreshes. The dashboard links to the official TWSE institutional trading report.

This release supports Windows 11 x64 with a single user and a local WebUI. Verify the Portable ZIP against `SHA256SUMS.txt`, extract it, and run `TWStockMonitor.exe`. The archive includes the MIT license, third-party notices, and data attribution. Quotes may be delayed, performance uses unadjusted prices, and the information does not constitute investment advice.

The release passed local manual acceptance, and the main browser workflows were verified in Microsoft Edge. Isolation between mutually untrusted Windows accounts and handoff through the system default browser association remain unverified. The optional external official historical CSV sample workflow was not run.
