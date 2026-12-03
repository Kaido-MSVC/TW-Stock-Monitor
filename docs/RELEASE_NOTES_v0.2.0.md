# TW Stock Monitor v0.2.0

[English](#english)

## 繁體中文

本版為台股盤後行情工具新增個股與加權指數歷史分析。可切換日／週／月 K、查看成交量與十字游標資訊，並查詢一、三、六個月、一年或自訂日期。週／月 K 會標示區間只涵蓋部分週期或尚未結束的週期。個股採未調整除權息的原始價格。

OpenAPI 提供最近一個交易日的個股行情與最新月份的指數 OHLC。查詢較早月份時，可依證交所適用條款手動下載官方 CSV 並匯入本機。離線時可查詢已有快取。完整 OHLC 保留同來源的收盤值，加權指數只有收盤資料時優先採用同日官方市場快照。

適用於 Windows 11 x64、單一使用者的本機 WebUI。本版已在 Microsoft Edge 驗證。下載 Portable ZIP 後，請先核對 SHA-256，完整解壓縮並執行 `TWStockMonitor.exe`。ZIP 隨附 MIT 授權、第三方授權及資料聲明。 [官方開放資料授權](https://data.gov.tw/license) · [證交所網站使用條款](https://www.twse.com.tw/zh/terms/use.html)

## English

This release adds history for listed securities and TAIEX to the end-of-day dashboard. It provides daily, weekly, and monthly candlesticks, volume, crosshair details, and one-, three-, six-month, one-year, or custom ranges. Weekly and monthly candles are marked when the selected range cuts through a period or when the period is still open. Stock prices are unadjusted for corporate actions.

OpenAPI provides the latest trading day for stocks and the latest month for index OHLC. Older months can be imported from official CSV files downloaded manually under the applicable TWSE terms. Existing data remains available offline. Full OHLC retains the close from the same report. For close-only TAIEX data, the official daily market snapshot takes priority.

This release supports Windows 11 x64 with a single user and a local WebUI. It was verified in Microsoft Edge. Check the Portable ZIP against the SHA-256 list, extract it, and run `TWStockMonitor.exe`. The ZIP includes the MIT license, third-party notices, and data attribution. [Open Government Data License](https://data.gov.tw/en/license) · [TWSE website terms of use](https://www.twse.com.tw/zh/terms/use.html)
