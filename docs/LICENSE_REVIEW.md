# 授權與再散布檢查

本機候選版使用的自有程式碼以 MIT 授權，由 SPDX MIT 範本填入 Kaido-MSVC 著作權聲明。隨附第三方原始授權與著作權資訊。資料使用政府資料開放授權條款－第1版，見 [DATA_SOURCES.md](DATA_SOURCES.md)。

| 元件 | 凍結版本及範圍 | 授權與驗證 |
| --- | --- | --- |
| Go | 1.27.5，EXE 內 Go runtime、標準函式庫及相關 vendored 套件 | BSD-3-Clause。保留 GOROOT LICENSE、PATENTS 及使用到的 vendor 聲明。 |
| SQLite | SQLite 3.54.1 及 modernc.org/sqlite 1.64.0 | SQLite 為公有領域、Go 驅動為 BSD-3-Clause。Go 建置資訊顯示 `CGO_ENABLED=0`。保留 upstream 的 LICENSE、LICENSE-SQLITE、LICENSE-3RD-PARTY 等。 [SQLite 授權](https://sqlite.org/copyright.html) |
| Go 相依 | 依 Windows amd64 Go 建置資訊的實際模組清單 | MIT／BSD-3-Clause。每個模組原文及 modernc 上游繼承聲明附在 `licenses/`。Go 模組圖上的純開發項目依上游授權，掃描到 MPL 等上游圖項目不代表已連入 Windows EXE。 |
| Vue | 3.5.48 與四個 Vue 執行期子套件 | MIT，保留 npm 原文。 |
| Vuetify | Vuetify 4.4.3、@vuetify/v0 1.5.1 | MIT，根據鎖定版本套件的 LICENSE.md 核對著作權與條文。以本機 SPDX MIT 範本填入兩者上游聲明，隨附於 licenses/vuetify 及 licenses/vuetify-v0。 |
| 圖表 | Lightweight Charts 5.4.0 及 fancy-canvas 2.1.0 | Apache-2.0 與 MIT。保留 npm 隨附 LICENSE，並從相符官方標籤取得 NOTICE 及 fancy-canvas LICENSE。圖表的 `attributionLogo` 已啟用，另有可見的 TradingView 連結，About 頁也有歸屬資訊。 [Lightweight Charts NOTICE](https://github.com/tradingview/lightweight-charts/blob/v5.4.0/NOTICE) · [fancy-canvas LICENSE](https://github.com/tradingview/fancy-canvas/blob/2.1.0/LICENSE) |
| 建置與驗證工具 | TypeScript 6.0.3、Vite 8.4.6、Vue 外掛 6.1.2、vue-tsc 3.4.4、ESLint 10.17.0、tsx 4.23.18、Playwright 1.66.1 | 開發期執行，工具本體與 node_modules 未隨附。TypeScript 和 Playwright 採 Apache-2.0，Vite、Vue 外掛與 vue-tsc 採 MIT；完整鎖定版清單見 pnpm-lock.yaml。 |
| 字型及圖示 | Windows／瀏覽器系統字型及專案自有標誌 | 系統字型依使用者環境提供。自有標誌及 CSS 隨 MIT 程式碼發行，未打包字型。 |

`THIRD_PARTY_NOTICES.txt` 是散布成品的索引，`licenses/` 中保留完整元件聲明。Windows 版本資源由自有 `release/version.rc` 產生。Portable 候選 ZIP 未攜帶行情快取、建置工具或使用者資料。資料引用與匯出須遵守官方顯名要求。

## 發布前複核

2026-12-01 逐一核對官方資料集目錄與 OpenAPI 的端點、欄位、資料提供機關及第 1 版資料授權。原始碼僅使用三個固定的 TWSE 盤後端點。WebUI 的「關於及授權」提供機關、資料集及授權連結，CSV 每列帶有交易日、來源、資料集及授權網址。兩份 README 的截圖保留圖表廠商標示，圖說也標出 2026 年資料來源與授權。

按實際 Windows EXE 的 Go 模組表及 npm 指定版本，比對全部 39 份既有第三方檔案與 Go 模組快取、Go 工具鏈、npm 套件及 TradingView 官方標籤的原文 SHA-256，均相符。Vue、fancy-canvas 和 Lightweight Charts 為瀏覽器執行期元件。TypeScript、Vite、vue-tsc、Playwright 與其他測試／建置工具只存在於開發環境。附帶的 SQLite／modernc 上游彙整授權聲明涵蓋上游模組圖中的其他工具及測試項目。可散布成品附上實際連入或嵌入元件的聲明。


## v0.2.0 正式發布複核

專案 MIT 條文與本機 SPDX 範本及已公開 v0.1.0 內容相符。執行期相依版本及 39 份第三方聲明沿用已核對的版本。新增指數 OHLC 使用資料集 11755 的最新月份 OpenAPI，依政府資料開放授權條款－第 1 版提供。既有三個 OpenAPI 資料集維持相同授權與顯名。歷史 CSV 由使用者依證交所適用條款自行取得，匯入內容只存於本機，正式 ZIP 未包含這些資料。 [資料來源](DATA_SOURCES.md) · [證交所網站使用條款](https://www.twse.com.tw/zh/terms/use.html)
