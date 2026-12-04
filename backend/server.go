package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const version = "1.0.0"

var (
	errBusy     = errors.New("已有更新作業執行中")
	errCooldown = errors.New("請在 30 秒後再試")
	assetPath   = regexp.MustCompile(`^/assets/index-[A-Za-z0-9_-]+\.(js|css)$`)
)

type app struct {
	store          *store
	ctx            context.Context
	stop           context.CancelFunc
	download       func(context.Context) (Snapshot, error)
	host           string
	dev            bool
	token          string
	historySlots   chan struct{}
	analysisWrite  chan struct{}
	downloadIndex  func(context.Context) ([]Bar, error)
	lastIndexStart time.Time // 由 analysisWrite 保護。
	referenceWrite chan struct{}
	referenceStart map[string]time.Time // 由 referenceWrite 保護。
	fetchReference map[string]func(context.Context, string) ([]map[string]string, error)

	mu           sync.Mutex
	lastStart    time.Time
	cancelUpdate context.CancelFunc
}

func newApp(ctx context.Context, stop context.CancelFunc, db *store, host string, dev bool) *app {
	var b [32]byte
	rand.Read(b[:])
	source := newTWSE()
	otc := newTWSE()
	return &app{
		ctx: ctx, stop: stop, store: db, host: host, dev: dev,
		token: hex.EncodeToString(b[:]), download: func(ctx context.Context) (Snapshot, error) {
			return downloadMarkets(ctx, source, otc)
		},
		historySlots:  make(chan struct{}, 2),
		analysisWrite: make(chan struct{}, 1), downloadIndex: source.downloadIndex,
		referenceWrite: make(chan struct{}, 1), referenceStart: make(map[string]time.Time),
		fetchReference: map[string]func(context.Context, string) ([]map[string]string, error){
			"listed": source.fetch, "otc": otc.fetch, "otc-market": otc.fetch,
		},
	}
}

func (a *app) update(parent context.Context, auto bool) error {
	a.mu.Lock()
	if a.cancelUpdate != nil {
		a.mu.Unlock()
		return errBusy
	}
	now := time.Now()
	if now.Sub(a.lastStart) < 30*time.Second {
		a.mu.Unlock()
		return errCooldown
	}
	ctx, cancel := context.WithTimeout(parent, 32*time.Second)
	a.cancelUpdate, a.lastStart = cancel, now
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.cancelUpdate = nil
		a.mu.Unlock()
	}()
	if auto {
		if err := a.store.markAuto(ctx, now.In(taipei).Format(time.DateOnly)); err != nil {
			return err
		}
	}
	snapshot, err := a.download(ctx)
	if err != nil {
		return err
	}
	return a.store.save(ctx, snapshot, time.Now())
}

func (a *app) autoLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if a.ctx.Err() != nil {
			return
		}
		due, err := a.store.autoDue(a.ctx, time.Now())
		if err == nil && due {
			err = a.update(a.ctx, true)
		}
		if err != nil && !errors.Is(err, errCooldown) && !errors.Is(err, errBusy) && a.ctx.Err() == nil {
			log.Printf("自動更新：%v", err)
		}
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *app) handler(web fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, map[string]string{"version": version})
	})
	mux.HandleFunc("GET /api/dashboard", func(w http.ResponseWriter, r *http.Request) {
		data, err := a.store.dashboard(r.Context())
		respond(w, data, err)
	})
	mux.HandleFunc("GET /api/metadata", func(w http.ResponseWriter, r *http.Request) {
		data, err := readConfig(r.Context(), a.store.db, "updateStatus", UpdateStatus{})
		respond(w, data, err)
	})
	mux.HandleFunc("GET /api/history/{code}", a.limitHistory(func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")
		if !stockCode.MatchString(code) || r.URL.RawQuery != "" {
			http.Error(w, "歷史查詢參數有誤", http.StatusBadRequest)
			return
		}
		data, err := a.store.history(r.Context(), code)
		respond(w, data, err)
	}))
	mux.HandleFunc("GET /api/analysis/{code}", a.limitHistory(a.analysisHandler))
	mux.HandleFunc("GET /api/reference/{exchange}/{code}", a.limitHistory(a.referenceHandler))
	mux.HandleFunc("POST /api/reference/{exchange}/{code}", a.referenceHandler)
	mux.HandleFunc("POST /api/analysis/{code}/refresh", a.refreshAnalysisHandler)
	mux.HandleFunc("POST /api/analysis/{code}/import", a.limitHistory(a.importAnalysisHandler))
	mux.HandleFunc("POST /api/analysis/{code}/clear", a.limitHistory(a.clearAnalysisHandler))
	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		data, err := a.store.settings(r.Context())
		respond(w, data, err)
	})
	mux.HandleFunc("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var settings Settings
		if !decode(w, r, &settings) {
			return
		}
		switch settings.Theme {
		case "system", "light", "dark":
			respond(w, settings, putConfig(r.Context(), a.store.db, "settings", settings))
		default:
			http.Error(w, "主題設定有誤", http.StatusBadRequest)
		}
	})
	mux.HandleFunc("PUT /api/watchlist/{code}", func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")
		if !stockCode.MatchString(code) {
			http.Error(w, "股票代號有誤", http.StatusBadRequest)
			return
		}
		var input struct {
			Add bool `json:"add"`
		}
		if !decode(w, r, &input) {
			return
		}
		respond(w, true, a.store.setWatch(r.Context(), code, input.Add))
	})
	mux.HandleFunc("POST /api/update", func(w http.ResponseWriter, r *http.Request) {
		err := a.update(r.Context(), false)
		switch {
		case err == nil:
			sendJSON(w, true)
		case errors.Is(err, errBusy), errors.Is(err, errCooldown):
			http.Error(w, err.Error(), http.StatusTooManyRequests)
		case errors.Is(err, context.Canceled):
			http.Error(w, "已取消更新，保留原有快取", http.StatusConflict)
		default:
			log.Printf("更新行情：%v", err)
			http.Error(w, "更新失敗，保留原有快取。請稍後再試。", http.StatusBadGateway)
		}
	})
	mux.HandleFunc("POST /api/cancel", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		if a.cancelUpdate != nil {
			a.cancelUpdate()
		}
		a.mu.Unlock()
		sendJSON(w, true)
	})
	mux.HandleFunc("POST /api/quit", func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, true)
		a.stop()
	})
	mux.HandleFunc("GET /api/export/{kind}", a.limitHistory(a.export))
	static := http.FileServerFS(web)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; font-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("Cache-Control", "no-store")
		if r.Host != a.host && !(a.dev && r.Host == "127.0.0.1:5173") {
			http.Error(w, "本機位址有誤", http.StatusForbidden)
			return
		}
		requestPath := r.URL.Path
		if path.Clean(requestPath) != requestPath || strings.ContainsRune(requestPath, '\\') || r.URL.EscapedPath() != requestPath {
			http.NotFound(w, r)
			return
		}
		isAPI := strings.HasPrefix(requestPath, "/api/")
		origin, hasOrigin := r.Header["Origin"]
		sameOrigin := len(origin) == 1 && origin[0] == "http://"+r.Host
		if hasOrigin && !sameOrigin || isAPI && r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "不允許跨來源請求", http.StatusForbidden)
			return
		}
		if !isAPI {
			if (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
				(requestPath == "/" || requestPath == "/mark.svg" || assetPath.MatchString(requestPath)) {
				static.ServeHTTP(w, r)
			} else {
				http.NotFound(w, r)
			}
			return
		}
		auth := r.Header.Values("Authorization")
		if len(auth) != 1 || subtle.ConstantTimeCompare([]byte(auth[0]), []byte("Bearer "+a.token)) != 1 {
			http.Error(w, "工作階段無效，請使用程式啟動時開啟的分頁。", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if !sameOrigin || contentType != "application/json" {
				http.Error(w, "本機請求驗證失敗，請重新載入頁面", http.StatusForbidden)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func (a *app) limitHistory(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case a.historySlots <- struct{}{}:
			defer func() { <-a.historySlots }()
		default:
			http.Error(w, "歷史查詢忙碌，請稍後再試。", http.StatusTooManyRequests)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		// 保留短暫的回應時間，讓查詢逾時時仍可回傳狀態。
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(6 * time.Second))
		next(w, r.WithContext(ctx))
	}
}

func decode(w http.ResponseWriter, r *http.Request, value any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "設定格式有誤", http.StatusBadRequest)
		return false
	}
	return true
}

func respond(w http.ResponseWriter, data any, err error) {
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			http.Error(w, "本機資料讀取逾時，請稍後再試。", http.StatusGatewayTimeout)
			return
		}
		log.Printf("本機資料庫：%v", err)
		http.Error(w, "本機資料讀寫失敗", http.StatusInternalServerError)
		return
	}
	sendJSON(w, data)
}

func sendJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("傳送資料：%v", err)
	}
}

func csvText(s string) string {
	t := strings.TrimLeftFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\ufeff' })
	if strings.HasPrefix(s, "\t") || strings.HasPrefix(s, "\r") || strings.HasPrefix(s, "\n") ||
		t != "" && strings.ContainsRune("=+-@＝＋－＠", []rune(t)[0]) {
		return "'" + s
	}
	return s
}

func csvNumber[T ~float64 | ~int64](v *T) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(*v)
}

func (a *app) export(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	query, parseErr := url.ParseQuery(r.URL.RawQuery)
	var quotes []Quote
	var err error
	switch {
	case parseErr == nil && kind == "stock" && len(query) == 1 && len(query["code"]) == 1 && stockCode.MatchString(query.Get("code")):
		quotes, err = a.store.history(r.Context(), query.Get("code"))
	case kind == "watchlist" && r.URL.RawQuery == "":
		quotes, err = a.store.watchedQuotes(r.Context())
	default:
		http.Error(w, "匯出參數有誤", http.StatusBadRequest)
		return
	}
	if err != nil {
		respond(w, nil, err)
		return
	}
	if err := r.Context().Err(); err != nil {
		respond(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(kind+".csv"))
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return
	}
	writer := csv.NewWriter(w)
	writer.UseCRLF = true
	if err := writer.Write([]string{"交易日期", "代號", "名稱", "開盤", "最高", "最低", "收盤", "漲跌", "漲跌幅(%)", "成交股數", "成交金額(元)", "成交筆數", "本益比", "殖利率(%)", "股價淨值比", "MA5", "MA10", "MA20", "資料來源", "資料集", "授權"}); err != nil {
		return
	}
	for _, q := range quotes {
		provider := dataProvider
		datasets := "上市個股日成交資訊 (STOCK_DAY_ALL)"
		if q.PE != nil || q.PB != nil || q.Yield != nil {
			datasets += "；上市個股日本益比、殖利率及股價淨值比（依代碼查詢） (BWIBBU_ALL)"
		}
		if q.Exchange == "otc" {
			provider = "證券櫃檯買賣中心／金融監督管理委員會證券期貨局"
			datasets = "上櫃股票收盤行情 (" + otcQuotes + ")"
			if q.PE != nil || q.PB != nil || q.Yield != nil {
				datasets += "；上櫃股票個股本益比、殖利率、股價淨值比 (" + otcRatios + ")"
			}
		}
		if err := writer.Write([]string{q.Date, csvText(q.Code), csvText(q.Name), csvNumber(q.Open), csvNumber(q.High), csvNumber(q.Low), csvNumber(q.Close), csvNumber(q.Change),
			csvNumber(q.Percent), csvNumber(q.Volume), csvNumber(q.Value), csvNumber(q.Trades), csvNumber(q.PE), csvNumber(q.Yield), csvNumber(q.PB),
			csvNumber(q.MA5), csvNumber(q.MA10), csvNumber(q.MA20), provider, datasets, dataLicense}); err != nil {
			return
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		log.Printf("傳送 CSV：%v", err)
	}
}
