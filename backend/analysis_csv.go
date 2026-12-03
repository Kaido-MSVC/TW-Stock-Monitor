package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxCSVBytes = 128 << 10

var reportMonth = regexp.MustCompile(`^([0-9]{2,3})年\s*([0-9]{1,2})月(?:\s|市場成交資訊|$)`)
var stockReport = regexp.MustCompile(`^[0-9]{2,3}年\s*[0-9]{1,2}月\s+([0-9A-Z]{2,12})\s+`)

func parseAnalysisCSV(text, code string, now time.Time) (string, []Bar, error) {
	invalid := errors.New("CSV 格式、代號或行情欄位有誤。請選擇證交所查詢頁下載的單月原始 CSV。")
	if len(text) > maxCSVBytes || !utf8.ValidString(text) {
		return "", nil, invalid
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	reader.FieldsPerRecord = -1
	title, err := reader.Read()
	if err != nil || len(title) == 0 {
		return "", nil, invalid
	}
	report := strings.TrimSpace(title[0])
	parts := reportMonth.FindStringSubmatch(report)
	if parts == nil {
		return "", nil, invalid
	}
	year, _ := strconv.Atoi(parts[1])
	month, _ := strconv.Atoi(parts[2])
	if month < 1 || month > 12 {
		return "", nil, invalid
	}
	reportDate := time.Date(year+1911, time.Month(month), 1, 0, 0, 0, 0, taipei)
	if reportDate.After(now.In(taipei)) {
		return "", nil, invalid
	}

	headers, err := reader.Read()
	if err != nil {
		return "", nil, invalid
	}
	columns := make(map[string]int, len(headers))
	for i, value := range headers {
		key := strings.TrimSpace(value)
		if key == "" {
			continue
		}
		if _, exists := columns[key]; exists {
			return "", nil, invalid
		}
		columns[key] = i
	}

	source := "csv"
	dateLabel, open, high, low, close, volume := "日期", "開盤價", "最高價", "最低價", "收盤價", "成交股數"
	required := []string{dateLabel, open, high, low, close, volume}
	minDate := stockHistoryStart
	if code == indexCode {
		minDate = indexHistoryStart
		if strings.Contains(report, "發行量加權股價指數歷史資料") {
			open, high, low, close = "開盤指數", "最高指數", "最低指數", "收盤指數"
			required = []string{dateLabel, open, high, low, close}
		} else if strings.Contains(report, "市場成交資訊") {
			source = "csv-volume"
			close = "發行量加權股價指數"
			required = []string{dateLabel, close, volume}
		} else {
			return "", nil, invalid
		}
	} else {
		match := stockReport.FindStringSubmatch(report)
		if match == nil || match[1] != code {
			return "", nil, invalid
		}
	}
	for _, key := range required {
		if _, ok := columns[key]; !ok {
			return "", nil, invalid
		}
	}

	bars := make([]Bar, 0, 24)
	seen := make(map[string]bool)
	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", nil, invalid
		}
		// 官網附註為獨立文字列，不當成行情，也不接受附註後的其他表格資料。
		if len(row) == 1 {
			if len(bars) == 0 || !strings.HasPrefix(strings.TrimSpace(row[0]), "說明") {
				return "", nil, invalid
			}
			for {
				note, err := reader.Read()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil || len(note) != 1 {
					return "", nil, invalid
				}
			}
			break
		}
		if len(row) != len(headers) || len(bars) >= 31 {
			return "", nil, invalid
		}
		field := func(key string) string {
			if i, ok := columns[key]; ok {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		date, err := tradeDate(field(dateLabel), now)
		if err != nil || date < minDate || date[:7] != reportDate.Format("2006-01") || seen[date] {
			return "", nil, invalid
		}
		b := Bar{date, number(field(open)), number(field(high)), number(field(low)), number(field(close)), count(field(volume))}
		if source == "csv-volume" {
			if b.Close == nil || *b.Close <= 0 || b.Volume == nil {
				return "", nil, invalid
			}
		} else if code == indexCode {
			if !b.hasPrices() {
				return "", nil, invalid
			}
		} else {
			missing := func(value string) bool {
				return value == "" || value == "--" || value == "---" || value == "----" || value == "除權息"
			}
			for _, key := range []string{open, high, low, close} {
				if v := field(key); number(v) == nil && !missing(v) {
					return "", nil, invalid
				}
			}
			if b.Open != nil && b.High != nil && b.Low != nil && b.Close != nil && !b.hasPrices() ||
				b.Volume == nil && !missing(field(volume)) {
				return "", nil, invalid
			}
		}
		seen[date] = true
		bars = append(bars, b)
	}
	if len(bars) == 0 {
		return "", nil, invalid
	}
	return source, bars, nil
}

func (a *app) importAnalysisHandler(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !validAnalysisCode(code) || r.URL.RawQuery != "" {
		http.Error(w, "代號或參數有誤。", http.StatusBadRequest)
		return
	}
	var input struct {
		CSV string `json:"csv"`
	}
	// JSON 字串逸出後可能比 CSV 原文長。
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*maxCSVBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "CSV 請求格式有誤或超過大小上限。", http.StatusBadRequest)
		return
	}
	source, bars, err := parseAnalysisCSV(input.CSV, code, time.Now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	select {
	case a.analysisWrite <- struct{}{}:
		defer func() { <-a.analysisWrite }()
	default:
		http.Error(w, errBusy.Error(), http.StatusTooManyRequests)
		return
	}
	err = a.store.saveBars(r.Context(), code, source, bars, time.Now())
	respond(w, len(bars), err)
}

func (a *app) clearAnalysisHandler(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !validAnalysisCode(code) || r.URL.RawQuery != "" {
		http.Error(w, "代號或參數有誤。", http.StatusBadRequest)
		return
	}
	var input struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &input) {
		return
	}
	if !input.Confirm {
		http.Error(w, "請確認清除歷史快取。", http.StatusBadRequest)
		return
	}
	select {
	case a.analysisWrite <- struct{}{}:
		defer func() { <-a.analysisWrite }()
	default:
		http.Error(w, errBusy.Error(), http.StatusTooManyRequests)
		return
	}
	_, err := a.store.db.ExecContext(r.Context(), "DELETE FROM analysis_cache WHERE code=?", code)
	respond(w, true, err)
}
