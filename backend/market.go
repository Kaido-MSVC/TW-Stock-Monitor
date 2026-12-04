package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	quoteSource  = "STOCK_DAY_ALL"
	ratioSource  = "BWIBBU_ALL"
	marketSource = "FMTQIK"
	dataProvider = "臺灣證券交易所／金融監督管理委員會證券期貨局"
	dataLicense  = "政府資料開放授權條款－第1版 https://data.gov.tw/license"
)

var taipei = time.FixedZone("Asia/Taipei", 8*60*60)
var stockCode = regexp.MustCompile("^[0-9A-Z]{2,12}$")
var tradingDateFormat = regexp.MustCompile(`^[0-9]{2,4}(?:[-][0-9]{2}[-][0-9]{2}|/[0-9]{2}/[0-9]{2}|[0-9]{4})$`)

type Quote struct {
	Exchange string   `json:"exchange,omitempty"`
	Code     string   `json:"code"`
	Name     string   `json:"name"`
	Date     string   `json:"date"`
	Open     *float64 `json:"open"`
	High     *float64 `json:"high"`
	Low      *float64 `json:"low"`
	Close    *float64 `json:"close"`
	Change   *float64 `json:"change"`
	Percent  *float64 `json:"percent"`
	Volume   *int64   `json:"volume"`
	Value    *int64   `json:"value"`
	Trades   *int64   `json:"trades"`
	PE       *float64 `json:"pe"`
	PB       *float64 `json:"pb"`
	Yield    *float64 `json:"yield"`
	MA5      *float64 `json:"ma5,omitempty"`
	MA10     *float64 `json:"ma10,omitempty"`
	MA20     *float64 `json:"ma20,omitempty"`
}

type Market struct {
	Date    string   `json:"date"`
	Index   *float64 `json:"index"`
	Change  *float64 `json:"change"`
	Percent *float64 `json:"percent"`
	Volume  *int64   `json:"volume"`
	Value   *int64   `json:"value"`
	Trades  *int64   `json:"trades"`
}

type Snapshot struct {
	Date      string
	Quotes    []Quote
	Markets   []Market
	RatioDate string
	OTC       *Snapshot
	Warning   string
}

type twse struct {
	client *http.Client
	now    func() time.Time
	gate   chan struct{}
	next   *time.Time
}

func newTWSE() twse {
	return twse{
		client: &http.Client{Timeout: 9 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		now:  time.Now,
		gate: make(chan struct{}, 1),
		next: new(time.Time),
	}
}

func (s twse) fetch(ctx context.Context, endpoint string) ([]map[string]string, error) {
	base, path := "https://openapi.twse.com.tw/v1/", "exchangeReport/"+endpoint
	maxBytes, maxRows := 4<<20, 10000
	switch endpoint {
	case quoteSource, ratioSource, marketSource:
	case indexOpenAPI:
		path = indexOpenAPI
	case otcQuotes, otcRatios, otcMarket, otcInstitutional, otcProfile, otcRevenue, otcDividend:
		base, path = "https://www.tpex.org.tw/openapi/v1/", endpoint
		if endpoint == otcQuotes {
			maxBytes, maxRows = 12<<20, 30000
		}
	case listedProfile, listedRevenue, listedDividend:
		path = endpoint
	default:
		return nil, errors.New("unknown data source")
	}
	select {
	case s.gate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-s.gate }()
	if wait := time.Until(*s.next); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	defer func() { *s.next = time.Now().Add(350 * time.Millisecond) }()
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxBytes)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxBytes {
		return nil, errors.New("response exceeds limit")
	}
	var rows []map[string]string
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, err
	}
	if (len(rows) == 0 && endpoint != listedDividend && endpoint != otcDividend) || len(rows) > maxRows {
		return nil, errors.New("unexpected number of data rows")
	}
	return rows, nil
}

func tradeDate(raw string, now time.Time) (string, error) {
	s := strings.TrimSpace(raw)
	if !tradingDateFormat.MatchString(s) {
		return "", fmt.Errorf("invalid trading date %q", raw)
	}
	s = strings.NewReplacer("/", "", "-", "").Replace(s)
	if len(s) == 7 || len(s) == 6 {
		year, err := strconv.Atoi(s[:len(s)-4])
		if err != nil || year < 1 {
			return "", errors.New("invalid ROC year")
		}
		s = fmt.Sprintf("%04d%s", year+1911, s[len(s)-4:])
	}
	d, err := time.ParseInLocation("20060102", s, taipei)
	if err != nil || d.Year() < 1900 || d.After(now.In(taipei)) || d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		return "", fmt.Errorf("invalid trading date %q", raw)
	}
	return d.Format(time.DateOnly), nil
}

func number(s string) *float64 {
	s = strings.NewReplacer(",", "", "−", "-", "＋", "+", "－", "-").Replace(strings.TrimSpace(s))
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e12 {
		return nil
	}
	return &v
}

func count(s string) *int64 {
	v, err := strconv.ParseInt(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), 10, 64)
	if err != nil || v < 0 || v > 1<<53-1 {
		return nil
	}
	return &v
}

func percent(close, change *float64) *float64 {
	if close == nil || change == nil || *close-*change <= 0 {
		return nil
	}
	previous := *close - *change
	value := 100 * (*change / previous)
	if math.IsInf(value, 0) || math.Abs(value) > 1e12 {
		return nil
	}
	return &value
}

func parseQuotes(rows []map[string]string, now time.Time) (string, []Quote, error) {
	quotes := make([]Quote, 0, len(rows))
	seen := make(map[string]bool)
	date := ""
	validClose := false
	for _, row := range rows {
		for _, key := range []string{"OpeningPrice", "HighestPrice", "LowestPrice", "ClosingPrice", "Change", "TradeVolume", "TradeValue", "Transaction"} {
			if _, ok := row[key]; !ok {
				return "", nil, fmt.Errorf("missing quote field %s", key)
			}
		}
		d, err := tradeDate(row["Date"], now)
		if err != nil || date != "" && d != date {
			return "", nil, errors.New("unexpected quote trading date")
		}
		date = d
		code, name := strings.TrimSpace(row["Code"]), strings.TrimSpace(row["Name"])
		if !stockCode.MatchString(code) || name == "" || len(name) > 144 || seen[code] {
			return "", nil, errors.New("invalid or duplicate security identity")
		}
		seen[code] = true
		q := Quote{Date: d, Code: code, Name: name, Open: number(row["OpeningPrice"]), High: number(row["HighestPrice"]),
			Low: number(row["LowestPrice"]), Close: number(row["ClosingPrice"]), Change: number(row["Change"]),
			Volume: count(row["TradeVolume"]), Value: count(row["TradeValue"]), Trades: count(row["Transaction"])}
		for _, field := range []**float64{&q.Open, &q.High, &q.Low, &q.Close} {
			if *field != nil && **field <= 0 {
				*field = nil
			}
		}
		validClose = validClose || q.Close != nil
		q.Percent = percent(q.Close, q.Change)
		quotes = append(quotes, q)
	}
	if !validClose {
		return "", nil, errors.New("no valid closing prices")
	}
	return date, quotes, nil
}

func applyRatios(rows []map[string]string, quotes []Quote, now time.Time) (string, error) {
	date := ""
	byCode := make(map[string]map[string]string, len(rows))
	for _, row := range rows {
		d, err := tradeDate(row["Date"], now)
		code := strings.TrimSpace(row["Code"])
		if err != nil || date != "" && d != date || !stockCode.MatchString(code) || byCode[code] != nil {
			return "", errors.New("invalid valuation snapshot")
		}
		date, byCode[code] = d, row
	}
	for i := range quotes {
		q := &quotes[i]
		if date == q.Date {
			row := byCode[q.Code]
			q.PE, q.PB, q.Yield = number(row["PEratio"]), number(row["PBratio"]), number(row["DividendYield"])
		}
	}
	return date, nil
}

func parseMarket(rows []map[string]string, now time.Time) ([]Market, error) {
	markets := make([]Market, 0, len(rows))
	seen := make(map[string]bool)
	for _, row := range rows {
		d, err := tradeDate(row["Date"], now)
		index := number(row["TAIEX"])
		if err != nil || index == nil || *index <= 0 || seen[d] {
			return nil, errors.New("invalid market snapshot")
		}
		seen[d] = true
		m := Market{Date: d, Index: index, Change: number(row["Change"]), Volume: count(row["TradeVolume"]),
			Value: count(row["TradeValue"]), Trades: count(row["Transaction"])}
		m.Percent = percent(m.Index, m.Change)
		markets = append(markets, m)
	}
	return markets, nil
}

func (s twse) download(ctx context.Context) (Snapshot, error) {
	var out Snapshot
	now := s.now()
	for _, endpoint := range []string{quoteSource, ratioSource, marketSource} {
		rows, err := s.fetch(ctx, endpoint)
		if err == nil {
			switch endpoint {
			case quoteSource:
				out.Date, out.Quotes, err = parseQuotes(rows, now)
			case ratioSource:
				out.RatioDate, err = applyRatios(rows, out.Quotes, now)
			case marketSource:
				out.Markets, err = parseMarket(rows, now)
			}
		}
		if err != nil {
			return Snapshot{}, fmt.Errorf("%s: %w", endpoint, err)
		}
	}
	return out, nil
}

func addMovingAverages(quotes []Quote) {
	for _, window := range []int{5, 10, 20} {
		values := make([]float64, window)
		n, sum := 0, 0.0
		for i := range quotes {
			q := &quotes[i]
			if q.Close == nil {
				continue
			}
			at := n % window
			sum += *q.Close - values[at]
			values[at] = *q.Close
			n++
			if n >= window {
				avg := sum / float64(window)
				switch window {
				case 5:
					q.MA5 = &avg
				case 10:
					q.MA10 = &avg
				case 20:
					q.MA20 = &avg
				}
			}
		}
	}
}
