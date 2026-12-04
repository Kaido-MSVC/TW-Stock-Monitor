package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"time"
)

const (
	indexCode         = "TAIEX"
	indexSource       = "MI_5MINS_HIST"
	indexOpenAPI      = "indicesReport/" + indexSource
	stockHistoryStart = "2010-01-04"
	indexHistoryStart = "1999-01-05"
)

type Bar struct {
	Date   string   `json:"date"`
	Open   *float64 `json:"open"`
	High   *float64 `json:"high"`
	Low    *float64 `json:"low"`
	Close  *float64 `json:"close"`
	Volume *int64   `json:"volume"`
}

func (b Bar) hasPrices() bool {
	return b.Open != nil && b.High != nil && b.Low != nil && b.Close != nil &&
		*b.Low > 0 && *b.Low <= min(*b.Open, *b.Close) && *b.High >= max(*b.Open, *b.Close)
}

type analysisResult struct {
	Bars            []Bar  `json:"bars"`
	SnapshotUpdated string `json:"snapshotUpdated"`
	IndexUpdated    string `json:"indexUpdated"`
	Imported        string `json:"imported"`
	HasExtra        bool   `json:"hasExtra"`
	Offline         bool   `json:"offline"`
	Warning         string `json:"warning,omitempty"`
}

type cachedBar struct {
	Bar
	Updated string `json:"updated"`
}

func (s *store) saveBars(ctx context.Context, code, source string, bars []Bar, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updated := now.UTC().Format(time.RFC3339)
	for _, bar := range bars {
		raw, err := json.Marshal(cachedBar{bar, updated})
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO analysis_cache VALUES(?,?,?,?)
            ON CONFLICT(code,source,date) DO UPDATE SET data=excluded.data`, code, source, bar.Date, string(raw)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *store) analysis(ctx context.Context, code, start, end string) (analysisResult, error) {
	out := analysisResult{Bars: []Bar{}}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	meta, err := readConfig(ctx, tx, "metadata", Metadata{})
	if err != nil {
		return out, err
	}
	out.SnapshotUpdated = meta.Downloaded
	if code != indexCode {
		var exchange sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT json_extract(data,'$.exchange')
			FROM quotes WHERE code=? ORDER BY date DESC LIMIT 1`, code).Scan(&exchange)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return out, err
		}
		if exchange.String == "otc" {
			meta, err = readConfig(ctx, tx, "otcMetadata", Metadata{})
			if err != nil {
				return out, err
			}
			out.SnapshotUpdated = meta.Downloaded
		}
	}
	err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM analysis_cache WHERE code=?)", code).Scan(&out.HasExtra)
	if err != nil {
		return out, err
	}

	day := make(map[string]Bar)
	for _, source := range []string{"csv", "csv-volume", "openapi"} {
		cached, err := readData[cachedBar](ctx, tx, `SELECT CASE WHEN length(CAST(data AS BLOB)) <= 1024 THEN data END
            FROM analysis_cache WHERE code=? AND source=? AND date BETWEEN ? AND ?`, code, source, start, end)
		if err != nil {
			return out, err
		}
		for _, b := range cached {
			date, err := time.Parse(time.DateOnly, b.Date)
			if err != nil || date.Format(time.DateOnly) != b.Date || b.Date < start || b.Date > end {
				return out, errors.New("invalid cached analysis date")
			}
			existing, exists := day[b.Date]
			switch source {
			case "csv-volume":
				// 市場成交資訊僅提供收盤與成交量，可與指數 OHLC 合併。
				if exists {
					existing.Volume = b.Volume
					day[b.Date] = existing
				} else {
					day[b.Date] = b.Bar
				}
				out.Imported = max(out.Imported, b.Updated)
			case "openapi":
				if b.Volume == nil {
					b.Volume = existing.Volume
				}
				day[b.Date] = b.Bar
				out.IndexUpdated = max(out.IndexUpdated, b.Updated)
			default:
				day[b.Date] = b.Bar
				out.Imported = max(out.Imported, b.Updated)
			}
		}
	}
	if code == indexCode {
		markets, err := readData[Market](ctx, tx, `SELECT CASE WHEN length(CAST(data AS BLOB)) <= 4096 THEN data END
            FROM market WHERE date BETWEEN ? AND ?`, start, end)
		if err != nil {
			return out, err
		}
		for _, m := range markets {
			if m.Date < start || m.Date > end {
				return out, errors.New("invalid cached market date")
			}
			if _, err := time.Parse(time.DateOnly, m.Date); err != nil {
				return out, err
			}
			b, exists := day[m.Date]
			if !exists {
				b = Bar{Date: m.Date}
			}
			// 保留同一份 OHLC 的收盤。缺少完整 OHLC 時，官方快照優先於匯入的成交量報表。
			if !b.hasPrices() && m.Index != nil && *m.Index > 0 {
				b.Close = m.Index
			}
			if m.Volume != nil {
				b.Volume = m.Volume
			}
			day[m.Date] = b
		}
	} else {
		quotes, err := readData[Quote](ctx, tx, `SELECT CASE WHEN length(CAST(data AS BLOB)) <= 4096 THEN data END
            FROM quotes WHERE code=? AND date BETWEEN ? AND ?`, code, start, end)
		if err != nil {
			return out, err
		}
		for _, q := range quotes {
			if q.Code != code || q.Date < start || q.Date > end {
				return out, errors.New("invalid cached quote identity")
			}
			if _, err := time.Parse(time.DateOnly, q.Date); err != nil {
				return out, err
			}
			day[q.Date] = Bar{q.Date, q.Open, q.High, q.Low, q.Close, q.Volume}
		}
	}
	for _, date := range slices.Sorted(maps.Keys(day)) {
		out.Bars = append(out.Bars, day[date])
	}
	return out, tx.Commit()
}

func (s twse) downloadIndex(ctx context.Context) ([]Bar, error) {
	rows, err := s.fetch(ctx, indexOpenAPI)
	if err != nil {
		return nil, err
	}
	if len(rows) > 31 {
		return nil, errors.New("unexpected index data length")
	}
	seen := make(map[string]bool, len(rows))
	bars := make([]Bar, 0, len(rows))
	var month string
	now := s.now()
	for _, row := range rows {
		date, err := tradeDate(row["Date"], now)
		if err != nil {
			return nil, err
		}
		if month == "" {
			month = date[:7]
		}
		b := Bar{date, number(row["OpeningIndex"]), number(row["HighestIndex"]), number(row["LowestIndex"]), number(row["ClosingIndex"]), nil}
		if date[:7] != month || date < indexHistoryStart || seen[date] || !b.hasPrices() {
			return nil, errors.New("invalid index price or date")
		}
		seen[date] = true
		bars = append(bars, b)
	}
	marketRows, err := s.fetch(ctx, marketSource)
	if err != nil {
		return nil, err
	}
	markets, err := parseMarket(marketRows, s.now())
	if err != nil {
		return nil, err
	}
	volume := make(map[string]*int64, len(markets))
	for _, m := range markets {
		volume[m.Date] = m.Volume
	}
	for i := range bars {
		bars[i].Volume = volume[bars[i].Date]
	}
	return bars, nil
}

func validAnalysisCode(code string) bool {
	return code == indexCode || stockCode.MatchString(code)
}

func analysisRange(r *http.Request, code string, now time.Time) (string, string, bool) {
	if len(r.URL.RawQuery) > 64 {
		return "", "", false
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return "", "", false
	}
	start, end := q.Get("start"), q.Get("end")
	minDate := stockHistoryStart
	if code == indexCode {
		minDate = indexHistoryStart
	}
	if _, err = time.Parse(time.DateOnly, start); err != nil {
		return "", "", false
	}
	if _, err = time.Parse(time.DateOnly, end); err != nil {
		return "", "", false
	}
	return start, end, len(q) == 2 && len(q["start"]) == 1 && len(q["end"]) == 1 &&
		start >= minDate && start <= end && end <= now.In(taipei).Format(time.DateOnly)
}

func (a *app) getAnalysis(w http.ResponseWriter, r *http.Request, refresh bool) {
	code := r.PathValue("code")
	start, end, valid := analysisRange(r, code, time.Now())
	if !validAnalysisCode(code) || !valid {
		http.Error(w, "歷史查詢日期或代號有誤。", http.StatusBadRequest)
		return
	}
	warning := ""
	offline := false
	if refresh {
		// 更新結束後仍保留時間讀取 SQLite，讓上游逾時時也能回傳快取。
		ctx, cancel := context.WithTimeout(r.Context(), 32*time.Second)
		err := a.refreshAnalysis(ctx, code)
		cancel()
		switch {
		case err == nil:
			if code != indexCode {
				status, statusErr := readConfig(r.Context(), a.store.db, "updateStatus", UpdateStatus{})
				if statusErr == nil {
					warning = status.Warning
				}
			}
		case r.Context().Err() != nil:
			return
		case errors.Is(err, errCooldown), errors.Is(err, errBusy):
			warning = err.Error()
		default:
			offline = true
			warning = "暫時無法取得有效的官方資料，顯示現有本機資料。"
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	out, err := a.store.analysis(ctx, code, start, end)
	out.Warning, out.Offline = warning, offline
	respond(w, out, err)
}

func (a *app) refreshAnalysis(ctx context.Context, code string) error {
	if code != indexCode {
		return a.update(ctx, false)
	}
	select {
	case a.analysisWrite <- struct{}{}:
		defer func() { <-a.analysisWrite }()
	default:
		return errBusy
	}
	now := time.Now()
	if now.Sub(a.lastIndexStart) < 30*time.Second {
		return errCooldown
	}
	a.lastIndexStart = now
	bars, err := a.downloadIndex(ctx)
	if err != nil {
		return err
	}
	if err := a.store.saveBars(ctx, code, "openapi", bars, time.Now()); err != nil {
		return fmt.Errorf("save index history: %w", err)
	}
	return nil
}

func (a *app) analysisHandler(w http.ResponseWriter, r *http.Request) {
	a.getAnalysis(w, r, false)
}

func (a *app) refreshAnalysisHandler(w http.ResponseWriter, r *http.Request) {
	a.getAnalysis(w, r, true)
}
