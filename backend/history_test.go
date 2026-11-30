package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func seedLongHistory(tb testing.TB) *store {
	tb.Helper()
	s, err := openStore(filepath.Join(tb.TempDir(), "history.sqlite"))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { s.db.Close() })
	_, err = s.db.ExecContext(tb.Context(), `
		WITH RECURSIVE seq(i,day) AS (
			VALUES(1,'1950-01-01')
			UNION ALL SELECT i+1,date(day,'+1 day') FROM seq WHERE i<?
		)
		INSERT INTO quotes
		SELECT '00400A',day,json_object('code','00400A','date',day,'close',i,'name','Fixture')
		FROM seq`, maxHistoryRows+1)
	if err != nil {
		tb.Fatal(err)
	}
	return s
}

func TestHistoryBoundsAndCancellation(t *testing.T) {
	s := seedLongHistory(t)
	ctx := t.Context()
	rows, err := s.history(ctx, "00400A")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != maxHistoryRows || rows[0].Date != "1950-01-02" || rows[18].MA20 != nil {
		t.Fatalf("unexpected bounded history size or date: %d", len(rows))
	}
	if last := rows[len(rows)-1]; last.MA20 == nil || *last.MA20 != maxHistoryRows-8.5 {
		t.Fatal("wrong MA20 at end of history")
	}
	if err := s.setWatch(ctx, "00400A", true); err != nil {
		t.Fatal(err)
	}
	watched, err := s.watchedQuotes(ctx)
	if err != nil || len(watched) != 1 || watched[0].Date != rows[len(rows)-1].Date {
		t.Fatalf("latest watchlist history: %v, %v", watched, err)
	}
	missing, err := s.history(ctx, "0050")
	if err != nil || len(missing) != 0 {
		t.Fatalf("invalid lookup: %v, %v", missing, err)
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 25*time.Millisecond)
	defer cancel()
	_, err = s.history(short, "00400A")
	conn.Close()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected database wait to honor the deadline, got %v", err)
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if _, err := s.history(canceled, "00400A"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestDatabaseFailurePreservesFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "monitor.sqlite")
	invalid := bytes.Repeat([]byte("invalid SQLite data "), 16)
	if err := os.WriteFile(file, invalid, 0600); err != nil {
		t.Fatal(err)
	}
	if s, err := openStore(file); err == nil {
		s.db.Close()
		t.Fatal("accepted a damaged database")
	}
	got, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(got, invalid) {
		t.Fatalf("damaged database was changed: %v", err)
	}

	s, err := openStore(filepath.Join(t.TempDir(), "cache.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	ctx := t.Context()
	for _, data := range []string{"{", string(bytes.Repeat([]byte("z"), 4097)), `{"code":"0050","date":"2026-02-30"}`} {
		_, err := s.db.ExecContext(ctx, "INSERT OR REPLACE INTO quotes VALUES(?,?,?)", "0050", "2026-11-27", data)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.history(ctx, "0050"); err == nil {
			t.Fatal("accepted damaged history row")
		}
	}
}

func TestReadWriteSnapshotConsistency(t *testing.T) {
	s, err := openStore(filepath.Join(t.TempDir(), "snapshot.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	ctx := t.Context()
	write := func(day string) error {
		return s.save(ctx, Snapshot{Date: day, Quotes: []Quote{{Code: "0050", Date: day, Name: "Fixture"}}}, time.Now())
	}
	if err := write("2026-11-26"); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	finished := make(chan error, 1)
	go func() {
		<-start
		finished <- write("2026-11-27")
	}()
	close(start)
	for range 8 {
		d, err := s.dashboard(ctx)
		if err != nil || len(d.Quotes) != 1 || d.Quotes[0].Date != d.Date {
			t.Errorf("partial snapshot: %v, %v", d, err)
		}
	}
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	d, err := s.dashboard(ctx)
	if err != nil || d.Date != "2026-11-27" {
		t.Fatalf("new snapshot missing: %v, %v", d, err)
	}
}

func BenchmarkBoundedHistory(b *testing.B) {
	s := seedLongHistory(b)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := s.history(b.Context(), "00400A"); err != nil {
			b.Fatal(err)
		}
	}
}
