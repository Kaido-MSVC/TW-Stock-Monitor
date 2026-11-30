package main

import (
	"context"
	"errors"
	"io/fs"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalWorkflow(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	path := filepath.Join(t.TempDir(), "行情 #1.sqlite")
	db, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.db.Close()
	host := "127.0.0.1:38169"
	app := newApp(ctx, stop, db, host, false)
	web, err := fs.Sub(assets, "webdist")
	if err != nil {
		t.Fatal(err)
	}
	handler := app.handler(web)

	call := func(method, path, requestHost, origin, token, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		r.Host = requestHost
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s => %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	origin := "http://" + host
	call("GET", "/", host, "", "", "", 200)
	call("GET", "/api/dashboard", host, "", "", "", 401)
	call("GET", "/api/dashboard", host, "", app.token, "", 200)
	call("GET", "/api/settings", host, "", "different-instance", "", 401)
	call("GET", "/api/session", host, "", "", "", 401)
	if session := call("GET", "/api/session", host, "", app.token, "", 200); strings.Contains(session, app.token) {
		t.Fatal("session response included the launch credential")
	}
	call("GET", "/api/session", "invalid.local", "", "", "", 403)
	call("GET", "/api/session", host, "https://invalid.local", "", "", 403)
	call("POST", "/api/update", host, origin, "", "{}", 401)
	call("PUT", "/api/watchlist/0050", host, origin, "", `{"add":true}`, 401)
	call("POST", "/api/quit", host, origin, "", "{}", 401)
	call("PUT", "/api/settings", host, "", app.token, `{"theme":"dark"}`, 403)
	call("GET", "/api/history/0050?limit=999999999", host, "", app.token, "", 400)
	call("GET", "/api/history/2330%20", host, "", app.token, "", 404)
	call("GET", "/api/export/stock?code=0050&code=2330", host, "", app.token, "", 400)
	for _, p := range []string{"/assets/", "/assets/../mark.svg", "/assets/%2e%2e/mark.svg", "/assets/%252e%252e/mark.svg", "/assets%5cmark.svg", "//mark.svg", "/monitor.sqlite", "/main.go", "/webdist/index.html", "/assets/index-hash.js.map"} {
		call("GET", p, host, "", "", "", 404)
	}
	call("PUT", "/api/settings", host, origin, app.token, `{"theme":"dark","auto":true}`, 200)
	call("PUT", "/api/settings", host, origin, app.token, `{"theme":"dark","unknown":true}`, 400)

	snap := Snapshot{Date: "2026-11-27", RatioDate: "2026-11-27", Quotes: []Quote{{Code: "0050", Name: " =1+1", Date: "2026-11-27", Close: pointer(60.0), Change: pointer(-1.0)}}}
	app.download = func(context.Context) (Snapshot, error) { return snap, nil }
	call("POST", "/api/update", host, origin, app.token, "{}", 200)
	call("POST", "/api/update", host, origin, app.token, "{}", 429)
	app.lastStart = time.Time{}
	snap.Quotes[0].Close = pointer(61.0)
	call("POST", "/api/update", host, origin, app.token, "{}", 200)
	call("PUT", "/api/watchlist/0050", host, origin, app.token, `{"add":true}`, 200)

	call("GET", "/api/export/stock?code=0050", host, "", "", "", 401)
	csv := call("GET", "/api/export/stock?code=0050", host, "", app.token, "", 200)
	if !strings.HasPrefix(csv, "\ufeff") || !strings.Contains(csv, "0050,' =1+1") || !strings.Contains(csv, "https://data.gov.tw/license") || !strings.Contains(csv, ",61,-1,") {
		t.Fatalf("unexpected CSV: %s", csv)
	}
	if csv := call("GET", "/api/export/watchlist", host, "", app.token, "", 200); !strings.Contains(csv, "0050") {
		t.Fatal(csv)
	}
	for _, cell := range []string{"=1", "+1", "-1", "@x", "\tfoo", " \ufeff＝1"} {
		if !strings.HasPrefix(csvText(cell), "'") {
			t.Errorf("CSV text was not protected: %q", cell)
		}
	}

	app.lastStart = time.Time{}
	app.download = func(context.Context) (Snapshot, error) { return Snapshot{}, errors.New("fixture offline") }
	call("POST", "/api/update", host, origin, app.token, "{}", 502)
	quotes, err := db.history(ctx, "0050")
	if err != nil || len(quotes) != 1 || *quotes[0].Close != 61 {
		t.Fatalf("cached history: %+v, %v", quotes, err)
	}
	for range cap(app.historySlots) {
		app.historySlots <- struct{}{}
	}
	call("GET", "/api/history/0050", host, "", app.token, "", 429)
	call("GET", "/api/export/watchlist", host, "", app.token, "", 429)
	for range cap(app.historySlots) {
		<-app.historySlots
	}

	app.lastStart = time.Time{}
	started := make(chan struct{})
	app.download = func(ctx context.Context) (Snapshot, error) {
		close(started)
		<-ctx.Done()
		return Snapshot{}, ctx.Err()
	}
	result := make(chan error, 1)
	go func() { result <- app.update(ctx, false) }()
	<-started
	if err := app.update(ctx, false); !errors.Is(err, errBusy) {
		t.Fatal(err)
	}
	call("POST", "/api/cancel", host, origin, app.token, "{}", 200)
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	reopened, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.db.Close()
	data, err := reopened.dashboard(ctx)
	if err != nil || len(data.Watchlist) != 1 || data.Watchlist[0] != "0050" || data.Date != snap.Date {
		t.Fatalf("%+v, %v", data, err)
	}
	call("PUT", "/api/watchlist/0050", host, origin, app.token, `{"add":false}`, 200)
	cfg, err := reopened.settings(ctx)
	if err != nil || !cfg.Auto || cfg.Theme != "dark" {
		t.Fatalf("%+v, %v", cfg, err)
	}
	call("POST", "/api/quit", host, origin, app.token, "{}", 200)
	if ctx.Err() == nil {
		t.Fatal("quit did not cancel server")
	}
}

func TestDailySchedule(t *testing.T) {
	ctx := t.Context()
	db, err := openStore(filepath.Join(t.TempDir(), "schedule.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.db.Close()
	weekday := time.Date(2026, 12, 1, 17, 0, 0, 0, taipei)
	due := func(now time.Time, want bool) {
		t.Helper()
		got, err := db.autoDue(ctx, now)
		if err != nil || got != want {
			t.Fatalf("autoDue(%s) = %v, %v, want %v", now, got, err, want)
		}
	}
	due(weekday, false)
	if err := putConfig(ctx, db.db, "settings", Settings{Theme: "system", Auto: true}); err != nil {
		t.Fatal(err)
	}
	due(weekday.Add(-time.Minute), false)
	due(weekday.AddDate(0, 0, 4), false)
	due(weekday, true)
	if err := db.markAuto(ctx, weekday.Format(time.DateOnly)); err != nil {
		t.Fatal(err)
	}
	due(weekday.Add(time.Hour), false)
	due(weekday.AddDate(0, 0, 1), true)
}
