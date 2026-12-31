# 建置 TW Stock Monitor

本次驗證環境使用 Windows x64、Go 1.27.5、Node.js 26.15.1、pnpm 12.31.0 與可執行的 x64 MinGW `windres`。後者只用於 Windows VERSIONINFO 資源。正式 Go EXE 以 CGO 關閉建置。

Go 模組維持 `go 1.27.4`，並指定 `toolchain go1.27.5`。建置時可用 `go -C backend version` 確認實際使用的工具鏈。兩份 README 列出原有的 Node.js 26.14.0 建置版本。

```powershell
.\scripts\build.ps1
.\scripts\package.ps1
```

建置指令使用 `pnpm install --frozen-lockfile`，依 `pnpm-lock.yaml` 安裝前端套件，再將 Vite 輸出寫入 `backend/webdist` 供 Go 嵌入。Go 模組及校驗值位於 `backend/go.mod` 和 `backend/go.sum`。封裝會檢查 EXE 版本，並在 `dist/v1.1.1` 產生 ZIP、獨立 EXE 及 SHA-256 清單。

## 本機開發與測試

先執行 `pnpm install --frozen-lockfile` 與 `pnpm build`，以建立 Go 所需的嵌入資源。分別在兩個主控台執行下列第一、第二行。將第一個主控台顯示的啟動網址連接埠由 38169 改為 5173 後開啟，保留同一個網址片段。啟動網址含本次執行的憑證，請妥善保管。請以獨立資料目錄測試。

```powershell
go -C backend run . -dev -no-browser -data-dir "$env:TEMP\TWStockMonitor-dev"
pnpm dev
```

```powershell
gofmt -l backend
go -C backend vet ./...
go -C backend test ./...
$env:CGO_ENABLED = '1'
go -C backend test -race ./...
pnpm typecheck
pnpm lint
pnpm test
pnpm audit
pnpm test:browser build/TWStockMonitor.exe
govulncheck -C backend ./...
```

瀏覽器測試預設使用已安裝的 Microsoft Edge。安裝 Playwright 固定版本的 Firefox 後，也可執行 `pnpm test:browser build/TWStockMonitor.exe build/firefox-evidence firefox`。測試另建暫存資料目錄，對官方 OpenAPI 完成一次一般更新，再以拒絕連線的本機代理重啟以驗證離線行為。長歷史情境使用瀏覽器內的合成資料回應。

Windows 預設瀏覽器關聯、使用者資料目錄及 Git 遠端均由各環境自行管理。

