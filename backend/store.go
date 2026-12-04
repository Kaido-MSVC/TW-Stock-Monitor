package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type store struct{ db *sql.DB }

const maxHistoryRows = 12000

type Metadata struct {
	Date       string `json:"date"`
	Downloaded string `json:"downloaded"`
	RatioDate  string `json:"ratioDate"`
}

type Dashboard struct {
	Metadata
	Update    UpdateStatus `json:"update"`
	OTC       Metadata     `json:"otc"`
	Quotes    []Quote      `json:"quotes"`
	Markets   []Market     `json:"markets"`
	Watchlist []string     `json:"watchlist"`
}

type UpdateStatus struct {
	Downloaded string `json:"downloaded"`
	Warning    string `json:"warning,omitempty"`
}

type Settings struct {
	Theme string `json:"theme"`
	Auto  bool   `json:"auto"`
}

func openStore(path string) (*store, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "_pragma=busy_timeout(4000)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS quotes (
			code TEXT NOT NULL, date TEXT NOT NULL, data TEXT NOT NULL,
			PRIMARY KEY(code,date)
		) WITHOUT ROWID;
		CREATE INDEX IF NOT EXISTS quotes_date ON quotes(date,code);
		CREATE TABLE IF NOT EXISTS market (date TEXT PRIMARY KEY, data TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS watchlist (code TEXT PRIMARY KEY);
		CREATE TABLE IF NOT EXISTS config (key TEXT PRIMARY KEY, value TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS revenue (
			source TEXT NOT NULL, code TEXT NOT NULL, period TEXT NOT NULL, data TEXT NOT NULL,
			PRIMARY KEY(source,code,period)
		) WITHOUT ROWID;
		CREATE TABLE IF NOT EXISTS analysis_cache (
			code TEXT NOT NULL, source TEXT NOT NULL, date TEXT NOT NULL, data TEXT NOT NULL,
			PRIMARY KEY(code,source,date)
		) WITHOUT ROWID;
	`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &store{db}, nil
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readData[T any](ctx context.Context, q queryer, query string, args ...any) ([]T, error) {
	return readRows(ctx, q, func(raw string) (v T, err error) {
		err = json.Unmarshal([]byte(raw), &v)
		return
	}, query, args...)
}

func readRows[T any](ctx context.Context, q queryer, parse func(string) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]T, 0)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		v, err := parse(raw)
		if err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}

func readConfig[T any](ctx context.Context, q queryer, key string, fallback T) (T, error) {
	data, err := readData[T](ctx, q, "SELECT value FROM config WHERE key=?", key)
	if err != nil || len(data) == 0 {
		return fallback, err
	}
	return data[0], nil
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func putConfig(ctx context.Context, e executor, key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = e.ExecContext(ctx, "INSERT INTO config VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, string(data))
	return err
}

func (s *store) save(ctx context.Context, snap Snapshot, downloaded time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var failures []error
	for _, feed := range []struct {
		key      string
		snapshot *Snapshot
	}{{"metadata", &snap}, {"otcMetadata", snap.OTC}} {
		if feed.snapshot == nil || feed.snapshot.Date == "" {
			continue
		}
		if err := saveSnapshot(ctx, tx, feed.key, *feed.snapshot, downloaded); err != nil {
			if !errors.Is(err, errOlderSnapshot) {
				return err
			}
			failures = append(failures, err)
		}
	}
	if len(failures) > 0 {
		feeds := 0
		if snap.Date != "" {
			feeds++
		}
		if snap.OTC != nil {
			feeds++
		}
		if len(failures) >= feeds {
			return failures[0]
		}
		snap.Warning = strings.TrimSpace(snap.Warning + " " + failures[0].Error())
	}
	if err := putConfig(ctx, tx, "updateStatus", UpdateStatus{downloaded.UTC().Format(time.RFC3339), snap.Warning}); err != nil {
		return err
	}
	return tx.Commit()
}

var errOlderSnapshot = errors.New("來源交易日早於本機資料，保留既有快取。")

func saveSnapshot(ctx context.Context, tx *sql.Tx, key string, snap Snapshot, downloaded time.Time) error {
	meta, err := readConfig(ctx, tx, key, Metadata{})
	if err != nil {
		return err
	}
	if snap.Date < meta.Date {
		return fmt.Errorf("%s：%w", map[string]string{"metadata": "上市", "otcMetadata": "上櫃"}[key], errOlderSnapshot)
	}
	ratioDate := snap.RatioDate
	if snap.Date == meta.Date && meta.RatioDate == snap.Date && snap.RatioDate != snap.Date {
		old, err := readData[Quote](ctx, tx, "SELECT data FROM quotes WHERE date=?", snap.Date)
		if err != nil {
			return err
		}
		byCode := make(map[string]Quote, len(old))
		for _, q := range old {
			byCode[q.Code] = q
		}
		for i := range snap.Quotes {
			q := &snap.Quotes[i]
			v := byCode[q.Code]
			if q.Exchange == v.Exchange {
				q.PE, q.PB, q.Yield = v.PE, v.PB, v.Yield
			}
		}
		ratioDate = meta.RatioDate
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO quotes VALUES(?,?,?)
		ON CONFLICT(code,date) DO UPDATE SET data=excluded.data
		WHERE ? != 'otcMetadata' OR json_extract(quotes.data,'$.exchange') = 'otc'`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, q := range snap.Quotes {
		val, err := json.Marshal(q)
		if err != nil {
			return err
		}
		if _, err := stmt.ExecContext(ctx, q.Code, q.Date, string(val), key); err != nil {
			return err
		}
	}
	for _, m := range snap.Markets {
		val, err := json.Marshal(m)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO market VALUES(?,?) ON CONFLICT(date) DO UPDATE SET data=excluded.data", m.Date, string(val)); err != nil {
			return err
		}
	}
	meta.Date, meta.Downloaded, meta.RatioDate = snap.Date, downloaded.UTC().Format(time.RFC3339), ratioDate
	return putConfig(ctx, tx, key, meta)
}

func (s *store) dashboard(ctx context.Context) (Dashboard, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Dashboard{}, err
	}
	defer tx.Rollback()
	meta, err := readConfig(ctx, tx, "metadata", Metadata{})
	if err != nil {
		return Dashboard{}, err
	}
	otc, err := readConfig(ctx, tx, "otcMetadata", Metadata{})
	if err != nil {
		return Dashboard{}, err
	}
	update, err := readConfig(ctx, tx, "updateStatus", UpdateStatus{Downloaded: meta.Downloaded})
	if err != nil {
		return Dashboard{}, err
	}
	all, err := readData[Quote](ctx, tx, "SELECT data FROM quotes WHERE date IN (?,?) ORDER BY code,date DESC", meta.Date, otc.Date)
	if err != nil {
		return Dashboard{}, err
	}
	quotes := make([]Quote, 0, len(all))
	for _, q := range all {
		if (q.Exchange == "otc" && q.Date != otc.Date) || (q.Exchange != "otc" && q.Date != meta.Date) {
			continue
		}
		if len(quotes) == 0 || quotes[len(quotes)-1].Code != q.Code {
			quotes = append(quotes, q)
		}
	}
	markets, err := readData[Market](ctx, tx, "SELECT data FROM (SELECT date,data FROM market ORDER BY date DESC LIMIT 120) ORDER BY date")
	if err != nil {
		return Dashboard{}, err
	}
	watch, err := readRows(ctx, tx, func(code string) (string, error) { return code, nil }, "SELECT code FROM watchlist ORDER BY code")
	if err != nil {
		return Dashboard{}, err
	}
	return Dashboard{Metadata: meta, Update: update, OTC: otc, Quotes: quotes, Markets: markets, Watchlist: watch}, tx.Commit()
}

func (s *store) history(ctx context.Context, code string) ([]Quote, error) {
	quotes, err := readData[Quote](ctx, s.db, `
		SELECT CASE WHEN length(CAST(data AS BLOB)) <= 4096 THEN data END
		FROM quotes WHERE code=? ORDER BY date DESC LIMIT ?`, code, maxHistoryRows)
	if err != nil {
		return nil, err
	}
	slices.Reverse(quotes)
	for i, q := range quotes {
		_, dateErr := time.Parse(time.DateOnly, q.Date)
		if dateErr != nil || q.Code != code || i > 0 && quotes[i-1].Date >= q.Date {
			return nil, errors.New("invalid cached quote identity or date order")
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	addMovingAverages(quotes)
	return quotes, nil
}

func (s *store) watchedQuotes(ctx context.Context) ([]Quote, error) {
	return readData[Quote](ctx, s.db, `
		SELECT CASE WHEN length(CAST(q.data AS BLOB)) <= 4096 THEN q.data END
		FROM watchlist w
		JOIN quotes q ON q.code=w.code AND q.date=(
			SELECT recent.date FROM quotes recent WHERE recent.code=w.code ORDER BY recent.date DESC LIMIT 1
		)
		ORDER BY w.code LIMIT ?`, maxHistoryRows)
}

func (s *store) setWatch(ctx context.Context, code string, add bool) error {
	if !add {
		_, err := s.db.ExecContext(ctx, "DELETE FROM watchlist WHERE code=?", code)
		return err
	}
	_, err := s.db.ExecContext(ctx, "INSERT OR IGNORE INTO watchlist SELECT code FROM quotes WHERE code=? LIMIT 1", code)
	return err
}

func (s *store) settings(ctx context.Context) (Settings, error) {
	return readConfig(ctx, s.db, "settings", Settings{Theme: "system"})
}

func (s *store) markAuto(ctx context.Context, day string) error {
	return putConfig(ctx, s.db, "auto", day)
}

func (s *store) autoDue(ctx context.Context, now time.Time) (bool, error) {
	local := now.In(taipei)
	if local.Weekday() == time.Saturday || local.Weekday() == time.Sunday || local.Hour() < 17 {
		return false, nil
	}
	settings, err := s.settings(ctx)
	if err != nil || !settings.Auto {
		return false, err
	}
	last, err := readConfig(ctx, s.db, "auto", "")
	if err != nil {
		return false, err
	}
	meta, err := readConfig(ctx, s.db, "updateStatus", UpdateStatus{})
	if err != nil {
		return false, err
	}
	if meta.Downloaded != "" {
		downloaded, err := time.Parse(time.RFC3339, meta.Downloaded)
		if err != nil {
			return false, fmt.Errorf("invalid saved download time: %w", err)
		}
		if downloaded.In(taipei).Format(time.DateOnly) == local.Format(time.DateOnly) && downloaded.In(taipei).Hour() >= 17 {
			return false, nil
		}
	}
	return last != local.Format(time.DateOnly), nil
}
