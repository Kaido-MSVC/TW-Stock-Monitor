package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func pointer[T any](value T) *T { return &value }

func TestTradingDates(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, taipei)
	for _, raw := range []string{"1151127", "115/11/27", "2026-11-27", "20261127"} {
		if date, err := tradeDate(raw, now); date != "2026-11-27" || err != nil {
			t.Errorf("date %q => %q, %v", raw, date, err)
		}
	}
	for _, raw := range []string{"1151131", "1151128", "20261202", "20-2611-27", "115-11/27", "not a date"} {
		if _, err := tradeDate(raw, now); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestMovingAverages(t *testing.T) {
	quotes := make([]Quote, 21)
	for i := range 20 {
		quotes[i+1].Close = pointer(float64(i + 1))
	}
	addMovingAverages(quotes)
	if quotes[0].MA5 != nil || quotes[4].MA5 != nil || *quotes[5].MA5 != 3 || quotes[19].MA20 != nil {
		t.Fatal("missing value or early window used")
	}
	last := quotes[20]
	if *last.MA5 != 18 || *last.MA10 != 15.5 || *last.MA20 != 10.5 {
		t.Fatalf("incorrect averages: %v %v %v", *last.MA5, *last.MA10, *last.MA20)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDownload(t *testing.T) {
	const quote = `[{"Date":"1151127","Code":"0050","Name":"合成資料","TradeVolume":"100","TradeValue":"1000","OpeningPrice":"10","HighestPrice":"12","LowestPrice":"9","ClosingPrice":"11","Change":"+1.00","Transaction":"2"},{"Date":"1151127","Code":"9999","Name":"停牌範例","TradeVolume":"0","TradeValue":"0","OpeningPrice":"--","HighestPrice":"--","LowestPrice":"--","ClosingPrice":"--","Change":"X0.00","Transaction":"0"}]`
	const ratios = `[{"Date":"1151126","Code":"0050","Name":"合成資料","PEratio":"10","DividendYield":"2","PBratio":"1"}]`
	const market = `[{"Date":"1151126","TAIEX":"10000","Change":"+100","TradeVolume":"100","TradeValue":"10000","Transaction":"100"}]`
	client := newTWSE()
	client.now = func() time.Time { return time.Date(2026, 12, 1, 12, 0, 0, 0, taipei) }
	client.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "openapi.twse.com.tw" || r.URL.Scheme != "https" {
			t.Fatalf("source %s", r.URL)
		}
		body := map[string]string{quoteSource: quote, ratioSource: ratios, marketSource: market}[r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]]
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	snap, err := client.download(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if snap.Date != "2026-11-27" || snap.RatioDate != "2026-11-26" || snap.Quotes[0].Code != "0050" ||
		snap.Quotes[0].PE != nil || *snap.Quotes[0].Percent != 10 || snap.Quotes[1].Close != nil ||
		snap.Quotes[1].Change != nil || *snap.Quotes[1].Volume != 0 || len(snap.Markets) != 1 {
		t.Fatalf("unexpected parsed snapshot: %+v", snap)
	}
	for name, body := range map[string]string{"unexpected object": `{"error":"bad"}`, "empty": `[]`, "too large": strings.Repeat(" ", (4<<20)+1)} {
		t.Run(name, func(t *testing.T) {
			client.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			if _, err := client.fetch(t.Context(), quoteSource); err == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
	client.client.Timeout = 25 * time.Millisecond
	client.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	if _, err := client.fetch(t.Context(), quoteSource); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
}
