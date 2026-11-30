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

