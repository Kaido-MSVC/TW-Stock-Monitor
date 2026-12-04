package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"
)

const (
	otcQuotes        = "tpex_mainboard_daily_close_quotes"
	otcRatios        = "tpex_mainboard_peratio_analysis"
	otcMarket        = "tpex_mainborad_highlight"
	otcInstitutional = "tpex_3insti_summary"
	otcProfile       = "mopsfin_t187ap03_O"
	otcRevenue       = "mopsfin_t187ap05_O"
	otcDividend      = "tpex_exright_prepost"
	listedProfile    = "opendata/t187ap03_L"
	listedRevenue    = "opendata/t187ap05_L"
	listedDividend   = "exchangeReport/TWT48U_ALL"
)

// 四碼股票及 00 開頭的 ETF／ETN。排除權證等其餘上櫃商品。
var otcSecurity = regexp.MustCompile(`^(?:[0-9]{4}|00[0-9]{2,4}[A-Z]?)$`)

func renameFields(source map[string]string, fields map[string]string) map[string]string {
	row := make(map[string]string, len(fields))
	for field, original := range fields {
		if value, ok := source[original]; ok {
			row[field] = value
		}
	}
	return row
}

func parseOTCQuotes(rows []map[string]string, now time.Time) (string, []Quote, error) {
	fields := map[string]string{
		"Code": "SecuritiesCompanyCode", "Name": "CompanyName", "Date": "Date",
		"OpeningPrice": "Open", "HighestPrice": "High", "LowestPrice": "Low", "ClosingPrice": "Close",
		"Change": "Change", "TradeVolume": "TradingShares", "TradeValue": "TransactionAmount",
		"Transaction": "TransactionNumber",
	}
	normalized := make([]map[string]string, 0, 1024)
	for _, row := range rows {
		if otcSecurity.MatchString(strings.TrimSpace(row["SecuritiesCompanyCode"])) {
			normalized = append(normalized, renameFields(row, fields))
		}
	}
	date, quotes, err := parseQuotes(normalized, now)
	for i := range quotes {
		quotes[i].Exchange = "otc"
	}
	return date, quotes, err
}

func (s twse) downloadOTC(ctx context.Context) (Snapshot, error) {
	var out Snapshot
	rows, err := s.fetch(ctx, otcQuotes)
	if err != nil {
		return out, err
	}
	out.Date, out.Quotes, err = parseOTCQuotes(rows, s.now())
	if err != nil {
		return Snapshot{}, err
	}
	if rows, err = s.fetch(ctx, otcRatios); err == nil {
		fields := map[string]string{"Code": "SecuritiesCompanyCode", "Date": "Date",
			"PEratio": "PriceEarningRatio", "PBratio": "PriceBookRatio", "DividendYield": "YieldRatio"}
		for i, row := range rows {
			rows[i] = renameFields(row, fields)
		}
		out.RatioDate, err = applyRatios(rows, out.Quotes, s.now())
	}
	if err != nil {
		log.Printf("更新上櫃估值：%v", err)
	}
	return out, nil
}

func downloadMarkets(ctx context.Context, listed, otc twse) (Snapshot, error) {
	type result struct {
		data Snapshot
		err  error
	}
	done := make(chan result, 1)
	go func() {
		data, err := otc.downloadOTC(ctx)
		done <- result{data, err}
	}()
	out, listedErr := listed.download(ctx)
	second := <-done
	if listedErr != nil && second.err != nil {
		return Snapshot{}, errors.Join(listedErr, fmt.Errorf("TPEx: %w", second.err))
	}
	if ctx.Err() != nil {
		return Snapshot{}, ctx.Err()
	}
	switch {
	case listedErr != nil:
		log.Printf("更新上市行情：%v", listedErr)
		out.Warning = "上市來源暫無有效回應，保留既有快取。"
	case second.err != nil:
		log.Printf("更新上櫃行情：%v", second.err)
		out.Warning = "上櫃來源暫無有效回應，保留既有快取。"
	}
	if second.err == nil {
		out.OTC = &second.data
	}
	return out, nil
}
