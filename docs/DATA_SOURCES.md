# 官方資料來源

確認日期 2026-12-01。固定基準網址為 `https://openapi.twse.com.tw/v1/exchangeReport/`。三個資料集皆由臺灣證券交易所刊載、金融監督管理委員會證券期貨局登錄，每日更新，政府資料開放平臺標示免費及政府資料開放授權條款－第1版。依授權及顯名義務可公開使用及再散布。 [官方 Swagger](https://openapi.twse.com.tw/v1/swagger.json) · [授權條文](https://data.gov.tw/license)

| 端點 | 資料集 | 實測回應及使用方式 |
| --- | --- | --- |
| [STOCK_DAY_ALL](https://openapi.twse.com.tw/v1/exchangeReport/STOCK_DAY_ALL) | [上市個股日成交資訊](https://data.gov.tw/dataset/11549) | 1,395 筆上市證券，交易日 2026-11-27。含 ROC 日期、代號、名稱、OHLC、價差、成交股數、成交金額、筆數。回應為一個交易日。 |
| [BWIBBU_ALL](https://openapi.twse.com.tw/v1/exchangeReport/BWIBBU_ALL) | [上市個股日本益比、殖利率及股價淨值比（依代碼查詢）](https://data.gov.tw/dataset/11547) | 1,088 筆，交易日 2026-11-27。以代號與交易日期與個股行情比對。 |
| [FMTQIK](https://openapi.twse.com.tw/v1/exchangeReport/FMTQIK) | [集中市場每日市場成交資訊](https://data.gov.tw/dataset/11672) | 20 筆，2026-11-02 至 2026-11-27。採用市場成交量、金額、筆數、發行量加權股價指數與價差。樣本範圍會隨來源更新。 |

官方 Swagger 與資料集頁未列可保證的每日發布時刻、固定歷史筆數或具體的請求頻率上限。程式以至少 350 ms 間隔依序請求三個資料集，兩次更新開始至少相隔 30 秒，無背景連線重試。自動模式平日 17:00 後至多嘗試一次，這是應用程式排程。程式以官方提供的交易日期儲存資料，實際資料可能較下載日早。

`STOCK_DAY_AVG_ALL` 只有收盤與月平均價，無所需的 OHLCV。`MI_INDEX` 的加權指數資訊與 FMTQIK 重疊。TWSE 官網另有歷史個股查詢端點，未取得與本版發布目的相符的獨立資料集再散布確認，因此本版從已確認的每日資料累積歷史。 [歷史個股查詢頁](https://accessibility.twse.com.tw/zh/trading/historical/stock-day.html)

原始資料欄位顯名於 WebUI、CSV 及 `DATA_LICENSE.txt`。SQLite 資料由已知固定來源寫入。ZIP 不預載行情。

發布前再次核對三個資料集原頁及 OpenAPI 路徑。最終瀏覽器回歸的個股資料為 2026-11-30，共 1,395 筆。公開 README 截圖在圖說列出使用的兩個資料集及授權。


## v0.2.0 歷史查詢

查核日期為 2026-12-03。現有 OpenAPI 端點繼續供應每日盤後快照，另外使用 Swagger 登載的 [MI_5MINS_HIST](https://openapi.twse.com.tw/v1/indicesReport/MI_5MINS_HIST) 取得最新月份每日加權指數 OHLC。它的 JSON 陣列包含 Date、OpeningIndex、HighestIndex、LowestIndex、ClosingIndex，未列日期或股票代號查詢參數。證交所及期貨局顯名與授權見 [政府資料開放平臺資料集 11755](https://data.gov.tw/dataset/11755)。指數成交股數依日期合併 FMTQIK。最新個股日行情仍由 STOCK_DAY_ALL 提供。

- 2026-12-03 實測 STOCK_DAY_ALL 為 1,396 筆，交易日 2026-12-02。MI_5MINS_HIST 與 FMTQIK 當時各有 12 月 1 至 2 日共兩筆。查詢日期切換只讀取本機 SQLite。
- 歷史月份可在證交所網站手動下載。個股報表公告自 2010-01-04 起，指數 OHLC 自 1999-01-05 起，市場成交資訊自 1990-01-04 起，程式的加權指數分析起始日以 OHLC 報表為準。選擇區間後可查詢本機累積或匯入的資料，上市前、休市、停牌或從未取得的日期可能無資料。 [個股日成交資訊](https://www.twse.com.tw/zh/trading/historical/stock-day.html) · [指數 OHLC](https://www.twse.com.tw/zh/indices/taiex/mi-5min-hist.html) · [市場成交量](https://www.twse.com.tw/zh/trading/historical/fmtqik.html)
- 證交所網站使用條款第六節限制未經同意的自動下載。應用程式只自動介接官方 OpenAPI，網站歷史 CSV 由使用者按適用條款自行取得。匯入的資料留在本機，不包含在發行檔或既有個股／自選股 CSV 匯出。 [證交所網站使用條款](https://www.twse.com.tw/zh/terms/use.html)
- 指數與快照更新共用一條依序處理的 OpenAPI 請求佇列，請求間隔至少 350 ms，單次 HTTP 逾時 9 秒，整次更新最多 32 秒。快照與指數各自有至少 30 秒更新冷卻時間。收到逾時、HTTP 429 或其他失敗就結束該次更新，不自動重試，仍可讀取本機資料。這些是程式的頻率限制，官方 Swagger 沒有公布數值配額。
- 指數保留完整 OHLC 中的同來源收盤值，OpenAPI OHLC 優先於匯入 OHLC。若只有收盤值，以同日官方快照 FMTQIK 優先於匯入的市場成交量報表。市場成交股數仍按交易日合併。
- 個股使用未調整除權息的原始價格。週／月 K 只使用所選區間內有效交易資料。跨週或跨月的局部區間依區間內第一筆完整開盤、最高、最低與最後完整收盤計算。缺少成交量的週／月保留空值，休市及未取得的日期不產生假資料。
