package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const fixtureStock = `"115年11月 2330 台積電 各日成交資訊"
"日期","成交股數","成交金額","開盤價","最高價","最低價","收盤價","漲跌價差","成交筆數","註記",
"115/11/03","1,200","140,000","110","126","105","120","+10","20","",
"115/11/02","0","0","--","--","--","--","--","0","",
"說明:"
"符號說明"
`

func TestAnalysisCSV(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, taipei)
	source, bars, err := parseAnalysisCSV(fixtureStock, "2330", now)
	if err != nil || source != "csv" || len(bars) != 2 || !bars[0].hasPrices() || *bars[0].Volume != 1200 ||
		bars[1].hasPrices() || *bars[1].Volume != 0 {
		t.Fatalf("source=%s bars=%+v err=%v", source, bars, err)
	}
	for name, input := range map[string]string{
		"symbol":           strings.Replace(fixtureStock, "2330", "0050", 1),
		"duplicate":        strings.Replace(fixtureStock, "115/11/02", "115/11/03", 1),
		"weekend":          strings.Replace(fixtureStock, "115/11/03", "115/11/01", 1),
		"wrong month":      strings.Replace(fixtureStock, "115/11/03", "115/10/30", 1),
		"invalid high":     strings.Replace(fixtureStock, `"126"`, `"106"`, 1),
		"bad field":        strings.Replace(fixtureStock, `"110"`, `"x"`, 1),
		"unexpected table": fixtureStock + "date,10\n",
		"truncated":        strings.Replace(fixtureStock, `"",""`, `""`, 1) + `"`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := parseAnalysisCSV(input, "2330", now); err == nil {
				t.Fatal("accepted invalid CSV")
			}
		})
	}
}

func TestIndexOpenAPI(t *testing.T) {
	const index = `[{"Date":"1151202","OpeningIndex":"100","HighestIndex":"110","LowestIndex":"95","ClosingIndex":"105"}]`
	const market = `[{"Date":"1151202","TAIEX":"105","TradeVolume":"1234567","TradeValue":"12345678","Transaction":"123","Change":"1"}]`
	for _, tc := range []struct {
		name, body  string
		status      int
		timeout, ok bool
	}{
		{"valid", index, 200, false, true},
		{"anomalous", "<html>blocked</html>", 200, false, false},
		{"duplicate", index[:len(index)-1] + "," + index[1:], 200, false, false},
		{"unavailable", index, 503, false, false},
		{"limited", index, 429, false, false},
		{"timeout", "", 200, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newTWSE()
			client.now = func() time.Time { return time.Date(2026, 12, 3, 12, 0, 0, 0, taipei) }
			client.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				var content string
				if tc.timeout {
					<-r.Context().Done()
					return nil, r.Context().Err()
				}
				switch r.URL.String() {
				case "https://openapi.twse.com.tw/v1/indicesReport/MI_5MINS_HIST":
					content = tc.body
				case "https://openapi.twse.com.tw/v1/exchangeReport/FMTQIK":
					content = market
				default:
					t.Fatal("unexpected API URL")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(content))}, nil
			})
			if tc.timeout {
				client.client.Timeout = 30 * time.Millisecond
			}
			bars, err := client.downloadIndex(t.Context())
			if tc.ok {
				if err != nil || len(bars) != 1 || *bars[0].Volume != 1234567 {
					t.Fatalf("%+v %v", bars, err)
				}
			} else if err == nil || len(bars) > 0 {
				t.Fatalf("expected failed fetch, got %+v %v", bars, err)
			}
			if tc.timeout && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal(err)
			}
		})
	}
}

func TestAnalysisCacheRoutes(t *testing.T) {
	ctx := t.Context()
	db, err := openStore(filepath.Join(t.TempDir(), "history.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.db.Close()
	host := "127.0.0.1:38169"
	a := newApp(ctx, func() {}, db, host, false)
	web, err := fs.Sub(assets, "webdist")
	if err != nil {
		t.Fatal(err)
	}
	handler := a.handler(web)
	call := func(method, path, origin, token, body string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+host+"/api/analysis/"+path, strings.NewReader(body))
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, status, w.Body)
		}
		return w.Body.String()
	}
	const query = "?start=2026-11-01&end=2026-11-30"
	origin := "http://" + host
	call("GET", "2330"+query, "", "", "", 401)
	call("GET", "2330"+query+"&start=2026-11-01", "", a.token, "", 400)
	call("GET", "2330?start=2026-11-30&end=2026-11-01", "", a.token, "", 400)
	call("POST", "2330/clear", "", a.token, `{"confirm":true}`, 403)
	call("POST", "2330/import", "https://example.test", a.token, `{}`, 403)
	call("POST", "2330/refresh"+query, origin, "", `{}`, 401)
	call("POST", "2330/clear", origin, a.token, `{}`, 400)
	call("POST", "2330/import", origin, a.token, strings.Repeat(" ", 2*maxCSVBytes+1), 400)
	payload, _ := json.Marshal(map[string]string{"csv": fixtureStock})
	call("POST", "0050/import", origin, a.token, string(payload), 400)
	call("POST", "2330/import", origin, a.token, string(payload), 200)
	call("POST", "2330/import", origin, a.token, string(payload), 200)
	body := call("GET", "2330"+query, "", a.token, "", 200)
	var result analysisResult
	if err := json.Unmarshal([]byte(body), &result); err != nil || len(result.Bars) != 2 ||
		result.Bars[0].Date != "2026-11-02" || result.Bars[1].Date != "2026-11-03" || result.Imported == "" {
		t.Fatalf("%s %v", body, err)
	}
	if err := db.save(ctx, Snapshot{Date: "2026-11-03", Quotes: []Quote{{Code: "2330", Date: "2026-11-03", Close: pointer(130.0)}}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := db.setWatch(ctx, "2330", true); err != nil {
		t.Fatal(err)
	}
	a.download = func(context.Context) (Snapshot, error) { return Snapshot{}, context.DeadlineExceeded }
	body = call("POST", "2330/refresh"+query, origin, a.token, `{}`, 200)
	if err := json.Unmarshal([]byte(body), &result); err != nil || !result.Offline || len(result.Bars) != 2 || *result.Bars[1].Close != 130 {
		t.Fatalf("%s %v", body, err)
	}
	call("POST", "2330/clear", origin, a.token, `{"confirm":true}`, 200)
	after, err := db.analysis(ctx, "2330", "2026-11-01", "2026-11-30")
	if err != nil || len(after.Bars) != 1 || after.HasExtra || after.Imported != "" {
		t.Fatalf("%+v %v", after, err)
	}
	watch, err := db.watchedQuotes(ctx)
	if err != nil || len(watch) != 1 {
		t.Fatalf("%+v %v", watch, err)
	}
}

func TestIndexCloseSourcePrecedence(t *testing.T) {
	ctx := t.Context()
	db, err := openStore(filepath.Join(t.TempDir(), "history.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.db.Close()
	const day = "2026-11-02"
	now := time.Date(2026, 11, 3, 12, 0, 0, 0, taipei)
	save := func(source string, bar Bar) {
		t.Helper()
		bar.Date = day
		if err := db.saveBars(ctx, indexCode, source, []Bar{bar}, now); err != nil {
			t.Fatal(err)
		}
	}
	check := func(close float64, hasPrices bool, volume int64) {
		t.Helper()
		result, err := db.analysis(ctx, indexCode, day, day)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Bars) != 1 {
			t.Fatalf("expected one bar, got %+v", result.Bars)
		}
		got := result.Bars[0]
		if got.Close == nil || *got.Close != close || got.hasPrices() != hasPrices || got.Volume == nil || *got.Volume != volume {
			t.Fatalf("got bar %+v, want close %.2f, complete OHLC %t, volume %d", got, close, hasPrices, volume)
		}
	}
	save("csv-volume", Bar{Close: pointer(98.0), Volume: pointer(int64(150))})
	check(98, false, 150)
	if err := db.save(ctx, Snapshot{Date: day, Markets: []Market{{Date: day, Index: pointer(101.0), Volume: pointer(int64(200))}}}, now); err != nil {
		t.Fatal(err)
	}
	check(101, false, 200)
	save("csv", Bar{Open: pointer(99.0), High: pointer(110.0), Low: pointer(97.0), Close: pointer(102.0)})
	check(102, true, 200)
	save("openapi", Bar{Open: pointer(100.0), High: pointer(111.0), Low: pointer(96.0), Close: pointer(103.0)})
	check(103, true, 200)
}
