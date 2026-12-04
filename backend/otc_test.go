package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestOTCQuotesAndIndependentMarketCache(t *testing.T) {
	ctx := t.Context()
	now := time.Date(2026, 11, 27, 20, 0, 0, 0, taipei)
	rows := []map[string]string{
		{"Date": "1151127", "SecuritiesCompanyCode": "6488", "CompanyName": "環球晶", "Open": "500", "High": "520", "Low": "497", "Close": "510", "Change": "+10", "TradingShares": "400", "TransactionAmount": "200000", "TransactionNumber": "5"},
		{"Date": "1151127", "SecuritiesCompanyCode": "00958B", "CompanyName": "ETF", "Open": "--", "High": "--", "Low": "--", "Close": "--", "Change": "--", "TradingShares": "0", "TransactionAmount": "0", "TransactionNumber": "0"},
		{"SecuritiesCompanyCode": "761019", "CompanyName": "排除權證"},
	}
	date, quotes, err := parseOTCQuotes(rows, now)
	if err != nil || date != "2026-11-27" || len(quotes) != 2 || quotes[0].Exchange != "otc" || *quotes[0].Percent != 2 || quotes[1].Close != nil {
		t.Fatalf("unexpected normalizer result: %s %#v %v", date, quotes, err)
	}
	if _, _, err := parseOTCQuotes(append(rows, rows[0]), now); err == nil {
		t.Fatal("duplicate quote accepted")
	}
	s, err := openStore(filepath.Join(t.TempDir(), "cache.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	listed := Snapshot{Date: date, Quotes: []Quote{{Code: "2330", Date: date, Close: pointer(1000.0)}}}
	if err := s.save(ctx, listed, now); err != nil {
		t.Fatal(err)
	}
	if err := s.save(ctx, Snapshot{OTC: &Snapshot{Date: date, Quotes: quotes}, Warning: "test partial"}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	dash, err := s.dashboard(ctx)
	if err != nil || len(dash.Quotes) != 3 || dash.OTC.Date != date || dash.Update.Warning != "test partial" || dash.Downloaded == dash.OTC.Downloaded {
		t.Fatalf("unexpected market cache: %#v %v", dash, err)
	}
	if err := s.save(ctx, Snapshot{OTC: &Snapshot{Date: "2026-11-26"}}, now); !errors.Is(err, errOlderSnapshot) {
		t.Fatalf("old snapshot cache should remain: %v", err)
	}
	bars, err := s.analysis(ctx, "6488", date, date)
	if err != nil || len(bars.Bars) != 1 || bars.SnapshotUpdated != dash.OTC.Downloaded {
		t.Fatalf("missing OTC history: %#v %v", bars, err)
	}
}

func TestReferenceRevenueAndFutureAnnouncedEvent(t *testing.T) {
	now := time.Date(2026, 11, 27, 20, 0, 0, 0, taipei)
	ctx := context.Background()
	duplicates := []map[string]string{
		{"公司代號": "6488", "資料年月": "11509", "產業別": "甲"},
		{"公司代號": "6488", "資料年月": "11509", "產業別": "乙"},
	}
	if _, err := referenceRows(otcRevenue, duplicates, now); err == nil {
		t.Fatal("duplicate reporting period accepted")
	}
	path := filepath.Join(t.TempDir(), "cache.sqlite")
	s, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, month := range []string{"11509", "11510"} {
		rows, err := referenceRows(otcRevenue, []map[string]string{{"公司代號": "6488", "資料年月": month,
			"營業收入-當月營收": "12345", "營業收入-去年同月增減(%)": "--"}}, now)
		if err != nil || len(rows) != 1 || rows[0].Yearly != nil || *rows[0].Value != 12345 {
			t.Fatalf("unexpected revenue: %#v %v", rows, err)
		}
		if err := s.saveReference(ctx, otcRevenue, rows, now); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := referenceRows(otcDividend, []map[string]string{{"SecuritiesCompanyCode": "6488", "ExRrightsExDividendDate": "1151201",
		"ExRrightsExDividend": "除息", "CashDividend": "2.5"}}, now)
	if err != nil || rows[0].Date != "2026-12-01" {
		t.Fatalf("future announced date rejected: %#v %v", rows, err)
	}
	if err := s.saveReference(ctx, otcDividend, rows, now); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	feeds, err := s.readReference(ctx, "otc", "6488")
	if err != nil || len(feeds) != 3 || len(feeds[1].Rows) != 2 || feeds[1].Rows[0].Date != "2026-10" ||
		len(feeds[2].Rows) != 1 || *feeds[2].Rows[0].Value != 2.5 {
		t.Fatalf("did not preserve reference data: %#v %v", feeds, err)
	}
	feeds, err = s.readReference(ctx, "otc", "2330")
	if err != nil || len(feeds[1].Rows) != 0 || len(feeds[2].Rows) != 0 {
		t.Fatalf("incorrect cross-symbol result: %#v %v", feeds, err)
	}
}
