package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

type referenceRow struct {
	Code    string   `json:"code,omitempty"`
	Date    string   `json:"date,omitempty"`
	Name    string   `json:"name,omitempty"`
	Kind    string   `json:"kind,omitempty"`
	Value   *float64 `json:"value"`
	Prior   *float64 `json:"prior,omitempty"`
	YearAgo *float64 `json:"yearAgo,omitempty"`
	Change  *float64 `json:"change,omitempty"`
	Yearly  *float64 `json:"yearly,omitempty"`
	Up      *int64   `json:"up,omitempty"`
	Down    *int64   `json:"down,omitempty"`
	Flat    *int64   `json:"flat,omitempty"`
	Missing *int64   `json:"missing,omitempty"`
}

type referenceFeed struct {
	Updated string         `json:"updated"`
	Rows    []referenceRow `json:"rows"`
}

var referenceSources = map[string][]string{
	"listed":     {listedProfile, listedRevenue, listedDividend},
	"otc":        {otcProfile, otcRevenue, otcDividend},
	"otc-market": {otcMarket, otcInstitutional},
}

func textField(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 180 || value == "-" || value == "－" {
		return ""
	}
	return value
}

func calendarDate(value string) string {
	value = strings.TrimSpace(value)
	if !tradingDateFormat.MatchString(value) {
		return ""
	}
	value = strings.NewReplacer("/", "", "-", "").Replace(value)
	if len(value) == 6 || len(value) == 7 {
		year, _ := strconv.Atoi(value[:len(value)-4])
		if year < 1 {
			return ""
		}
		value = fmt.Sprintf("%04d%s", 1911+year, value[len(value)-4:])
	}
	date, err := time.Parse("20060102", value)
	if err != nil || date.Year() < 1900 || date.Year() > 2200 {
		return ""
	}
	return date.Format(time.DateOnly)
}

func referenceRows(source string, rows []map[string]string, now time.Time) ([]referenceRow, error) {
	result := make([]referenceRow, 0, len(rows))
	seen := make(map[string]bool)
	var marketDate string
	for _, raw := range rows {
		var row referenceRow
		switch source {
		case listedProfile:
			row = referenceRow{Code: raw["公司代號"], Name: textField(raw["公司名稱"]), Kind: textField(raw["產業別"]),
				Date: calendarDate(raw["上市日期"]), Value: number(raw["實收資本額"])}
		case otcProfile:
			row = referenceRow{Code: raw["SecuritiesCompanyCode"], Name: textField(raw["CompanyName"]), Kind: textField(raw["SecuritiesIndustryCode"]),
				Date: calendarDate(raw["DateOfListing"]), Value: number(raw["Paidin.Capital.NTDollars"])}
		case listedRevenue, otcRevenue:
			month := strings.TrimSpace(raw["資料年月"])
			day := calendarDate(month + "01")
			if day == "" || day > now.In(taipei).Format(time.DateOnly) {
				return nil, errors.New("invalid revenue month")
			}
			row = referenceRow{Code: raw["公司代號"], Date: day[:7], Kind: textField(raw["產業別"]),
				Value: number(raw["營業收入-當月營收"]), Prior: number(raw["營業收入-上月營收"]),
				YearAgo: number(raw["營業收入-去年當月營收"]), Change: number(raw["營業收入-上月比較增減(%)"]),
				Yearly: number(raw["營業收入-去年同月增減(%)"])}
		case listedDividend:
			row = referenceRow{Code: raw["Code"], Date: calendarDate(raw["Date"]), Kind: textField(raw["Exdividend"]), Value: number(raw["CashDividend"])}
		case otcDividend:
			row = referenceRow{Code: raw["SecuritiesCompanyCode"], Date: calendarDate(raw["ExRrightsExDividendDate"]),
				Kind: textField(raw["ExRrightsExDividend"]), Value: number(raw["CashDividend"])}
		case otcMarket, otcInstitutional:
			date, err := tradeDate(raw["Date"], now)
			if err != nil || (marketDate != "" && marketDate != date) {
				return nil, errors.New("invalid reference market date")
			}
			marketDate = date
			row.Date = date
			if source == otcMarket {
				row.Value, row.Change = number(raw["CloseIndex"]), number(raw["IndexChange"])
				if row.Value == nil || *row.Value <= 0 {
					return nil, errors.New("invalid OTC index")
				}
				row.Up, row.Down, row.Flat = count(raw["PriceRiseCompanyNumbers"]), count(raw["PriceDeclineCompanyNumbers"]), count(raw["PriceFlatCompanyNumbers"])
				row.Missing = count(raw["UnmatchedCompanyNumbersSuspensionStocksIncluded"])
			} else {
				row.Name = textField(raw["Investor"])
				if row.Name == "" {
					return nil, errors.New("missing investor category")
				}
				row.Value = number(raw["Net"])
			}
		}
		row.Code = strings.TrimSpace(row.Code)
		if source != otcMarket && source != otcInstitutional && !stockCode.MatchString(row.Code) {
			return nil, errors.New("invalid reference security")
		}
		if (source == listedDividend || source == otcDividend) && (row.Date == "" || row.Kind == "") {
			return nil, errors.New("invalid dividend event")
		}
		if source == listedProfile || source == otcProfile {
			if row.Name == "" {
				return nil, errors.New("missing issuer name")
			}
		}
		key := row.Code + "|" + row.Date + "|" + row.Kind
		switch source {
		case listedProfile, otcProfile:
			key = row.Code
		case listedRevenue, otcRevenue:
			key = row.Code + "|" + row.Date
		case otcInstitutional:
			key = row.Name
		}
		if seen[key] {
			return nil, errors.New("duplicate reference row")
		}
		seen[key] = true
		result = append(result, row)
	}
	return result, nil
}

func (s *store) saveReference(ctx context.Context, source string, rows []referenceRow, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if source == listedRevenue || source == otcRevenue {
		stmt, err := tx.PrepareContext(ctx, `INSERT INTO revenue VALUES(?,?,?,?)
			ON CONFLICT(source,code,period) DO UPDATE SET data=excluded.data`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, row := range rows {
			raw, err := json.Marshal(row)
			if err != nil {
				return err
			}
			if _, err := stmt.ExecContext(ctx, source, row.Code, row.Date, string(raw)); err != nil {
				return err
			}
		}
		rows = nil
	}
	if err := putConfig(ctx, tx, "reference/"+source, referenceFeed{now.UTC().Format(time.RFC3339), rows}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *store) readReference(ctx context.Context, exchange, code string) ([]referenceFeed, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	feeds := make([]referenceFeed, 0, len(referenceSources[exchange]))
	for _, source := range referenceSources[exchange] {
		feed, err := readConfig(ctx, tx, "reference/"+source, referenceFeed{})
		if err != nil {
			return nil, err
		}
		if source == listedRevenue || source == otcRevenue {
			feed.Rows, err = readData[referenceRow](ctx, tx, `SELECT data FROM revenue
				WHERE source=? AND code=? ORDER BY period DESC LIMIT 24`, source, code)
			if err != nil {
				return nil, err
			}
		} else if code != "" {
			feed.Rows = slices.DeleteFunc(feed.Rows, func(row referenceRow) bool { return row.Code != code })
		}
		if feed.Rows == nil {
			feed.Rows = []referenceRow{}
		}
		feeds = append(feeds, feed)
	}
	return feeds, tx.Commit()
}

func referenceTarget(r *http.Request) (string, string, bool) {
	exchange, code := r.PathValue("exchange"), r.PathValue("code")
	if exchange == "otc-market" {
		return exchange, "", code == "market" && r.URL.RawQuery == ""
	}
	return exchange, code, (exchange == "listed" || exchange == "otc") &&
		stockCode.MatchString(code) && r.URL.RawQuery == ""
}

func (a *app) referenceHandler(w http.ResponseWriter, r *http.Request) {
	exchange, code, ok := referenceTarget(r)
	if !ok {
		http.Error(w, "資料查詢參數有誤。", http.StatusBadRequest)
		return
	}
	warning := ""
	if r.Method == http.MethodPost {
		select {
		case a.referenceWrite <- struct{}{}:
			defer func() { <-a.referenceWrite }()
		default:
			http.Error(w, "正在更新公開資料。", http.StatusTooManyRequests)
			return
		}
		if time.Since(a.referenceStart[exchange]) < 5*time.Minute {
			http.Error(w, "此資料來源請間隔五分鐘再更新。", http.StatusTooManyRequests)
			return
		}
		a.referenceStart[exchange] = time.Now()
		ctx, cancel := context.WithTimeout(r.Context(), 31*time.Second)
		for _, source := range referenceSources[exchange] {
			rows, err := a.fetchReference[exchange](ctx, source)
			if err == nil {
				rows, err := referenceRows(source, rows, time.Now())
				if err == nil {
					err = a.store.saveReference(ctx, source, rows, time.Now())
				}
			}
			if err != nil {
				log.Printf("更新公開資料 %s：%v", source, err)
				warning = "部分資料來源更新失敗。請查看各項資料的下載時間。"
			}
		}
		cancel()
	}
	feeds, err := a.store.readReference(r.Context(), exchange, code)
	respond(w, struct {
		Feeds   []referenceFeed `json:"feeds"`
		Warning string          `json:"warning,omitempty"`
	}{feeds, warning}, err)
}
