package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	eastMoneyFundEstimateURL = "https://fundgz.1234567.com.cn/js/"
	eastMoneyFundNAVURL      = "https://api.fund.eastmoney.com/f10/lsjz"
)

type eastMoneyFundEstimate struct {
	FundCode string `json:"fundcode"`
	Name     string `json:"name"`
	NAVDate  string `json:"jzrq"`
	NAV      string `json:"dwjz"`
	Estimate string `json:"gsz"`
	Change   string `json:"gszzl"`
	Time     string `json:"gztime"`
}

type eastMoneyFundNAVRow struct {
	Date             string `json:"FSRQ"`
	UnitNAV          string `json:"DWJZ"`
	AccumulatedNAV   string `json:"LJJZ"`
	ChangePercentage string `json:"JZZZL"`
}

func (a *App) fetchEastMoneyFundQuote(ctx context.Context, asset Asset) (Quote, error) {
	if asset.Market != "基金" {
		return Quote{}, errors.New("fund estimate supports 基金 only")
	}
	config, err := a.dataSourceConfig("eastmoney")
	if err != nil {
		return Quote{}, err
	}
	if !config.Enabled {
		return Quote{}, errors.New("EastMoney data source is disabled")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, eastMoneyFundEstimateURL+url.PathEscape(asset.Code)+".js", nil)
	if err != nil {
		return Quote{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Referer", "https://fund.eastmoney.com/")
	resp, err := a.client.Do(req)
	if err != nil {
		return a.latestFundNAVQuote(ctx, asset, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		return a.latestFundNAVQuote(ctx, asset, fmt.Errorf("fund estimate http %d", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return Quote{}, err
	}
	estimate, err := parseEastMoneyFundEstimate(body)
	if err != nil {
		return a.latestFundNAVQuote(ctx, asset, err)
	}
	price := parseFloat(estimate.Estimate)
	previous := parseFloat(estimate.NAV)
	if price <= 0 {
		price = previous
	}
	if price <= 0 {
		return a.latestFundNAVQuote(ctx, asset, errors.New("fund estimate returned no NAV"))
	}
	fetchedAt, tradingDay := fundEstimateTimes(estimate)
	expireAt := time.Now().Add(5 * time.Minute).Format(time.RFC3339)
	return Quote{
		AssetID: asset.ID, Price: round4(price), PrevClose: round4(previous), Open: round4(previous),
		Change: round4(price - previous), ChangePercent: round2(parseFloat(estimate.Change)),
		High: round4(math.Max(price, previous)), Low: round4(math.Min(price, previous)),
		Amount: 0, Turnover: 0, PE: 0, PB: 0, Source: "eastmoney_fund_estimate",
		FetchedAt: fetchedAt, TradingDay: tradingDay, Cached: false, CacheExpireAt: expireAt,
	}, nil
}

func parseEastMoneyFundEstimate(body []byte) (eastMoneyFundEstimate, error) {
	raw := strings.TrimSpace(string(body))
	start, end := strings.Index(raw, "("), strings.LastIndex(raw, ")")
	if start < 0 || end <= start {
		return eastMoneyFundEstimate{}, errors.New("invalid fund estimate JSONP")
	}
	var estimate eastMoneyFundEstimate
	if err := json.Unmarshal([]byte(raw[start+1:end]), &estimate); err != nil {
		return eastMoneyFundEstimate{}, err
	}
	if estimate.FundCode == "" {
		return eastMoneyFundEstimate{}, errors.New("empty fund estimate")
	}
	return estimate, nil
}

func fundEstimateTimes(estimate eastMoneyFundEstimate) (string, string) {
	location := time.FixedZone("CST", 8*60*60)
	if parsed, err := time.ParseInLocation("2006-01-02 15:04", estimate.Time, location); err == nil {
		return parsed.Format(time.RFC3339), parsed.Format("2006-01-02")
	}
	now := time.Now()
	return now.Format(time.RFC3339), defaultString(estimate.NAVDate, now.Format("2006-01-02"))
}

func (a *App) latestFundNAVQuote(ctx context.Context, asset Asset, cause error) (Quote, error) {
	rows, err := a.fetchEastMoneyFundNAVRows(ctx, asset.Code, "", "", 2)
	if err != nil || len(rows) == 0 {
		if err == nil {
			err = errors.New("empty fund NAV history")
		}
		return Quote{}, fmt.Errorf("%v; NAV fallback failed: %w", cause, err)
	}
	latest := rows[0]
	price := parseFloat(latest.UnitNAV)
	previous := price
	if len(rows) > 1 {
		previous = parseFloat(rows[1].UnitNAV)
	}
	fetchedAt := nowString()
	return Quote{
		AssetID: asset.ID, Price: round4(price), PrevClose: round4(previous), Open: round4(previous),
		Change: round4(price - previous), ChangePercent: round2(parseFloat(latest.ChangePercentage)),
		High: round4(math.Max(price, previous)), Low: round4(math.Min(price, previous)),
		Source: "eastmoney_fund_nav", FetchedAt: fetchedAt, TradingDay: latest.Date,
		Cached: false, CacheExpireAt: time.Now().Add(6 * time.Hour).Format(time.RFC3339),
	}, nil
}

func (a *App) fetchEastMoneyFundKLines(ctx context.Context, asset Asset, period string, start string, end string) ([]KLine, error) {
	if asset.Market != "基金" {
		return nil, errors.New("fund NAV history supports 基金 only")
	}
	if period != "日线" && period != "周线" && period != "月线" {
		return nil, fmt.Errorf("场外基金仅支持日线、周线和月线净值曲线，不支持 %s", period)
	}
	config, err := a.dataSourceConfig("eastmoney")
	if err != nil {
		return nil, err
	}
	if !config.Enabled {
		return nil, errors.New("EastMoney data source is disabled")
	}
	navRows, err := a.fetchEastMoneyFundNAVRows(ctx, asset.Code, start, end, 260)
	if err != nil {
		return nil, err
	}
	if len(navRows) == 0 {
		return nil, errors.New("empty EastMoney fund NAV response")
	}
	now := nowString()
	expire := time.Now().Add(6 * time.Hour).Format(time.RFC3339)
	rows := make([]KLine, 0, len(navRows))
	var previous float64
	for index := len(navRows) - 1; index >= 0; index-- {
		item := navRows[index]
		closeValue := parseFloat(item.UnitNAV)
		if closeValue <= 0 {
			continue
		}
		openValue := previous
		if openValue <= 0 {
			openValue = closeValue
		}
		rows = append(rows, KLine{
			AssetID: asset.ID, Date: normalizeDate(item.Date), Open: round4(openValue),
			High: round4(math.Max(openValue, closeValue)), Low: round4(math.Min(openValue, closeValue)),
			Close: round4(closeValue), Volume: 0, Amount: 0, Source: "eastmoney_fund_nav_derived",
			FetchedAt: now, TradingDay: item.Date, Cached: false, CacheExpireAt: expire,
		})
		previous = closeValue
	}
	if period == "日线" {
		return rows, nil
	}
	return aggregateFundKLines(rows, period), nil
}

func (a *App) fetchEastMoneyFundNAVRows(ctx context.Context, code, start, end string, pageSize int) ([]eastMoneyFundNAVRow, error) {
	requested := pageSize
	if requested <= 0 {
		requested = 100
	}
	perPage := requested
	// The API accepts a larger pageSize but currently caps every response at
	// 20 rows. Match that real limit so pagination does not stop after page one.
	if perPage > 20 {
		perPage = 20
	}
	pageCount := (requested + perPage - 1) / perPage
	allRows := make([]eastMoneyFundNAVRow, 0, requested)
	for page := 1; page <= pageCount; page++ {
		values := url.Values{}
		values.Set("fundCode", code)
		values.Set("pageIndex", fmt.Sprintf("%d", page))
		values.Set("pageSize", fmt.Sprintf("%d", perPage))
		// EastMoney returns Data:null when only one side of the date range is
		// present. Fetch bounded pages and apply an incomplete range locally.
		if start != "" && end != "" {
			values.Set("startDate", start)
			values.Set("endDate", end)
		} else {
			values.Set("startDate", "")
			values.Set("endDate", "")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, eastMoneyFundNAVURL+"?"+values.Encode(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")
		req.Header.Set("Accept", "application/json, text/plain, */*")
		req.Header.Set("Referer", "https://fundf10.eastmoney.com/")
		resp, err := a.client.Do(req)
		if err != nil {
			return nil, err
		}
		var payload struct {
			Data *struct {
				Rows []eastMoneyFundNAVRow `json:"LSJZList"`
			} `json:"Data"`
			ErrorCode int    `json:"ErrCode"`
			ErrorMsg  string `json:"ErrMsg"`
		}
		decodeErr := json.NewDecoder(resp.Body).Decode(&payload)
		resp.Body.Close()
		if resp.StatusCode >= http.StatusBadRequest {
			return nil, fmt.Errorf("fund NAV http %d", resp.StatusCode)
		}
		if decodeErr != nil {
			return nil, decodeErr
		}
		if payload.ErrorCode != 0 {
			return nil, fmt.Errorf("fund NAV error %d: %s", payload.ErrorCode, payload.ErrorMsg)
		}
		if payload.Data == nil {
			return nil, fmt.Errorf("fund NAV response is missing Data on page %d", page)
		}
		allRows = append(allRows, payload.Data.Rows...)
		if len(payload.Data.Rows) < perPage || len(allRows) >= requested {
			break
		}
	}
	filtered := make([]eastMoneyFundNAVRow, 0, len(allRows))
	for _, row := range allRows {
		if start != "" && row.Date < start {
			continue
		}
		if end != "" && row.Date > end {
			continue
		}
		filtered = append(filtered, row)
	}
	if len(filtered) > requested {
		filtered = filtered[:requested]
	}
	return filtered, nil
}

func aggregateFundKLines(rows []KLine, period string) []KLine {
	if len(rows) == 0 {
		return rows
	}
	buckets := map[string][]KLine{}
	keys := make([]string, 0)
	for _, row := range rows {
		parsed, err := time.Parse("2006-01-02", row.Date)
		if err != nil {
			continue
		}
		key := parsed.Format("2006-01")
		if period == "周线" {
			year, week := parsed.ISOWeek()
			key = fmt.Sprintf("%04d-W%02d", year, week)
		}
		if _, ok := buckets[key]; !ok {
			keys = append(keys, key)
		}
		buckets[key] = append(buckets[key], row)
	}
	sort.Strings(keys)
	result := make([]KLine, 0, len(keys))
	for _, key := range keys {
		group := buckets[key]
		merged := group[0]
		merged.Date = group[len(group)-1].Date
		merged.Close = group[len(group)-1].Close
		for _, row := range group[1:] {
			merged.High = math.Max(merged.High, row.High)
			merged.Low = math.Min(merged.Low, row.Low)
		}
		result = append(result, merged)
	}
	return result
}

func round4(value float64) float64 {
	return math.Round(value*10000) / 10000
}
