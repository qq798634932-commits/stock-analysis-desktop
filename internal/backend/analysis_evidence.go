package backend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	EvidenceAvailable      = "available"
	EvidenceConfirmedEmpty = "confirmed_empty"
	EvidenceUnavailable    = "unavailable"
	EvidenceFailed         = "failed"
	EvidenceStale          = "stale"
	evidenceCacheVersion   = "v6"
)

type EvidenceItem struct {
	ID                string   `json:"id"`
	Dimension         string   `json:"dimension"`
	Label             string   `json:"label"`
	RawValue          any      `json:"rawValue"`
	Value             string   `json:"value"`
	Unit              string   `json:"unit"`
	Direction         string   `json:"direction"`
	Source            string   `json:"source"`
	SourceURL         string   `json:"sourceUrl"`
	DataTime          string   `json:"dataTime"`
	ReportPeriod      string   `json:"reportPeriod"`
	TradingDay        string   `json:"tradingDay"`
	FetchedAt         string   `json:"fetchedAt"`
	JudgmentRule      string   `json:"judgmentRule"`
	QualityStatus     string   `json:"qualityStatus"`
	ScoreContribution *float64 `json:"scoreContribution"`
	EvidenceGroup     string   `json:"evidenceGroup,omitempty"`
	SourceLevel       string   `json:"sourceLevel,omitempty"`
	FactStatus        string   `json:"factStatus,omitempty"`
	MergedSourceCount int      `json:"mergedSourceCount,omitempty"`
	Cached            bool     `json:"cached"`
	EventType         string   `json:"eventType,omitempty"`
	Relevance         int      `json:"relevance,omitempty"`
	DedupKey          string   `json:"dedupKey,omitempty"`
}

type DimensionAnalysis struct {
	Name               string         `json:"name"`
	Status             string         `json:"status"`
	Conclusion         string         `json:"conclusion"`
	Evidence           []EvidenceItem `json:"evidence"`
	Sources            []string       `json:"sources"`
	DataTime           string         `json:"dataTime"`
	Cached             bool           `json:"cached"`
	Error              string         `json:"error,omitempty"`
	Methodology        string         `json:"methodology,omitempty"`
	QualityStatus      string         `json:"qualityStatus,omitempty"`
	EvidenceConfidence float64        `json:"evidenceConfidence"`
}

type AnalysisCoverage struct {
	CoveredDimensions int      `json:"coveredDimensions"`
	TotalDimensions   int      `json:"totalDimensions"`
	Percent           float64  `json:"percent"`
	MissingDimensions []string `json:"missingDimensions"`
	ScoreAllowed      bool     `json:"scoreAllowed"`
}

type StockEvidenceContext struct {
	AssetID    string              `json:"assetId"`
	Dimensions []DimensionAnalysis `json:"dimensions"`
	Coverage   AnalysisCoverage    `json:"coverage"`
	FetchedAt  string              `json:"fetchedAt"`
}

type evidenceFetchResult struct {
	Dimension DimensionAnalysis
	TTL       time.Duration
}

type moneyFlowPoint struct {
	Date      string
	MainNet   float64
	MainRatio float64
	Close     float64
	Turnover  float64
}

func (a *App) GetStockEvidence(assetID string, force bool) (StockEvidenceContext, error) {
	asset, err := a.assetByID(strings.TrimSpace(assetID))
	if err != nil {
		return StockEvidenceContext{}, err
	}
	if asset.Market != "A股" {
		dimensions := []DimensionAnalysis{
			unavailableDimension("基本面", "当前低成本证据源仅支持 A 股公司基本面。"),
			unavailableDimension("资金面", "当前低成本个股资金流仅支持 A 股。"),
			unavailableDimension("消息面", "当前公告与个股新闻证据源仅支持 A 股。"),
		}
		return StockEvidenceContext{AssetID: asset.ID, Dimensions: dimensions, Coverage: coverageForDimensions(dimensions, 3), FetchedAt: nowString()}, nil
	}

	fetchers := []struct {
		name string
		fn   func(context.Context, Asset) (evidenceFetchResult, error)
	}{
		{name: "基本面", fn: a.fetchFundamentalEvidenceWithMCP},
		{name: "资金面", fn: a.fetchMoneyFlowEvidenceWithMCP},
		{name: "消息面", fn: a.fetchMessageEvidenceWithMCP},
	}
	dimensions := make([]DimensionAnalysis, 0, len(fetchers))
	for _, fetcher := range fetchers {
		dimension, loadErr := a.loadOrFetchDimension(asset, fetcher.name, force, fetcher.fn)
		if loadErr != nil {
			dimension = failedDimension(fetcher.name, loadErr)
		}
		dimensions = append(dimensions, dimension)
	}
	return StockEvidenceContext{
		AssetID:    asset.ID,
		Dimensions: dimensions,
		Coverage:   coverageForDimensions(dimensions, 3),
		FetchedAt:  nowString(),
	}, nil
}

func (a *App) loadOrFetchDimension(asset Asset, name string, force bool, fetcher func(context.Context, Asset) (evidenceFetchResult, error)) (DimensionAnalysis, error) {
	cached, found, fresh, err := a.loadEvidenceCache(asset.ID, name)
	if err != nil {
		return DimensionAnalysis{}, err
	}
	if found && fresh && !force {
		cached.Cached = true
		for index := range cached.Evidence {
			cached.Evidence[index].Cached = true
		}
		return cached, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result, fetchErr := fetcher(ctx, asset)
	if fetchErr == nil {
		if result.TTL <= 0 {
			result.TTL = 30 * time.Minute
		}
		result.Dimension = finalizeDimensionEvidence(result.Dimension)
		if err := a.saveEvidenceCache(asset.ID, result.Dimension, result.TTL); err != nil {
			return DimensionAnalysis{}, err
		}
		return result.Dimension, nil
	}
	if found && (cached.Status == EvidenceAvailable || cached.Status == EvidenceConfirmedEmpty || cached.Status == EvidenceStale) {
		cached.Status = EvidenceStale
		cached.Cached = true
		cached.Error = fetchErr.Error()
		cached.Conclusion = "实时更新失败，当前展示最近一次真实缓存；请结合数据时间判断是否仍可使用。"
		for index := range cached.Evidence {
			cached.Evidence[index].Cached = true
		}
		return cached, nil
	}
	failed := failedDimension(name, fetchErr)
	_ = a.saveEvidenceCache(asset.ID, failed, 5*time.Minute)
	return failed, nil
}

func (a *App) loadEvidenceCache(assetID, dimension string) (DimensionAnalysis, bool, bool, error) {
	var payload, expiresAt string
	err := a.db.QueryRow(`SELECT payload_json, expires_at FROM analysis_evidence_cache WHERE asset_id=? AND dimension=?`, assetID, evidenceCacheKey(dimension)).Scan(&payload, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return DimensionAnalysis{}, false, false, nil
	}
	if err != nil {
		return DimensionAnalysis{}, false, false, err
	}
	var item DimensionAnalysis
	if err := json.Unmarshal([]byte(payload), &item); err != nil {
		return DimensionAnalysis{}, false, false, err
	}
	return item, true, !isExpired(expiresAt), nil
}

func (a *App) saveEvidenceCache(assetID string, dimension DimensionAnalysis, ttl time.Duration) error {
	if dimension.Evidence == nil {
		dimension.Evidence = []EvidenceItem{}
	}
	if dimension.Sources == nil {
		dimension.Sources = []string{}
	}
	payload, err := json.Marshal(dimension)
	if err != nil {
		return err
	}
	fetchedAt := nowString()
	expiresAt := time.Now().Add(ttl).Format(time.RFC3339)
	_, err = a.db.Exec(`
		INSERT INTO analysis_evidence_cache(asset_id, dimension, status, source, data_time, fetched_at, expires_at, payload_json, last_error)
		VALUES(?,?,?,?,?,?,?,?,?)
		ON CONFLICT(asset_id, dimension) DO UPDATE SET
		  status=excluded.status,
		  source=excluded.source,
		  data_time=excluded.data_time,
		  fetched_at=excluded.fetched_at,
		  expires_at=excluded.expires_at,
		  payload_json=excluded.payload_json,
		  last_error=excluded.last_error`,
		assetID, evidenceCacheKey(dimension.Name), dimension.Status, strings.Join(dimension.Sources, " + "), nullEmpty(dimension.DataTime), fetchedAt, expiresAt, string(payload), nullEmpty(dimension.Error))
	return err
}

func evidenceCacheKey(dimension string) string {
	return dimension + "@" + evidenceCacheVersion
}

func unavailableDimension(name, conclusion string) DimensionAnalysis {
	return DimensionAnalysis{Name: name, Status: EvidenceUnavailable, Conclusion: conclusion, Evidence: []EvidenceItem{}, Sources: []string{}}
}

func failedDimension(name string, err error) DimensionAnalysis {
	message := "数据源请求失败，当前没有可用于判断的真实数据。"
	detail := ""
	if err != nil {
		detail = err.Error()
	}
	return DimensionAnalysis{Name: name, Status: EvidenceFailed, Conclusion: message, Evidence: []EvidenceItem{}, Sources: []string{}, DataTime: nowString(), Error: detail}
}

func coverageForDimensions(dimensions []DimensionAnalysis, total int) AnalysisCoverage {
	covered := 0
	missing := make([]string, 0)
	for _, dimension := range dimensions {
		if (dimension.Status == EvidenceAvailable || dimension.Status == EvidenceConfirmedEmpty) &&
			(dimension.QualityStatus == "" || dimension.QualityStatus == "valid") {
			covered++
		} else {
			missing = append(missing, dimension.Name)
		}
	}
	percent := float64(0)
	if total > 0 {
		percent = float64(covered) / float64(total) * 100
	}
	return AnalysisCoverage{
		CoveredDimensions: covered,
		TotalDimensions:   total,
		Percent:           round2(percent),
		MissingDimensions: missing,
		ScoreAllowed:      percent >= 60,
	}
}

func finalizeDimensionEvidence(dimension DimensionAnalysis) DimensionAnalysis {
	fetchedAt := nowString()
	if dimension.QualityStatus == "" {
		if dimension.Status == EvidenceAvailable || dimension.Status == EvidenceConfirmedEmpty {
			dimension.QualityStatus = "valid"
		} else {
			dimension.QualityStatus = dimension.Status
		}
	}
	if dimension.Name == "资金面" && normalizeDate(dimension.DataTime) == "" &&
		(dimension.QualityStatus == "" || dimension.QualityStatus == "valid") {
		dimension.QualityStatus = "missing_time"
		dimension.Conclusion = "资金证据缺少明确交易日，只作提示，不参与评分。"
	}
	if dimension.Name == "资金面" && dimension.QualityStatus == "valid" && !containsEvidenceID(dimension.Evidence, "ten_day_main_net") {
		dimension.QualityStatus = "insufficient_history"
		dimension.Conclusion += " 当前只有单日或不足10个交易日的数据，只作提示，不参与评分。"
	}

	validCount := 0
	for index := range dimension.Evidence {
		item := &dimension.Evidence[index]
		if item.RawValue == nil {
			item.RawValue = item.Value
		}
		if item.FetchedAt == "" {
			item.FetchedAt = fetchedAt
		}
		if item.QualityStatus == "" {
			item.QualityStatus = "valid"
		}
		if item.DataTime == "" && item.QualityStatus == "valid" {
			item.QualityStatus = "missing_time"
		}
		switch dimension.Name {
		case "基本面":
			if item.ReportPeriod == "" {
				item.ReportPeriod = item.DataTime
			}
		case "资金面":
			if item.TradingDay == "" {
				item.TradingDay = normalizeDate(item.DataTime)
			}
			if item.TradingDay == "" {
				item.QualityStatus = "missing_time"
			}
		}
		if item.JudgmentRule == "" {
			item.JudgmentRule = evidenceJudgmentRule(item.ID, dimension.Name)
		}
		if item.EvidenceGroup == "" {
			item.EvidenceGroup = evidenceGroup(item.ID, dimension.Name)
		}
		if dimension.QualityStatus == "valid" && item.QualityStatus == "valid" {
			if weight := evidenceScoreWeight(item.ID, dimension.Name); weight > 0 {
				contribution := directionContribution(item.Direction, weight)
				item.ScoreContribution = &contribution
				validCount++
			}
		} else {
			item.ScoreContribution = nil
		}
	}
	normalizeEvidenceContributions(dimension.Evidence, 20)
	if dimension.Status == EvidenceAvailable && dimension.QualityStatus == "valid" && validCount == 0 {
		dimension.QualityStatus = "insufficient_verified_evidence"
		dimension.Conclusion += " 当前没有通过质量门槛的可评分证据，本维度不评分。"
	}
	if dimension.Status == EvidenceConfirmedEmpty && dimension.QualityStatus == "valid" {
		dimension.EvidenceConfidence = 90
	} else if dimension.QualityStatus != "valid" {
		dimension.EvidenceConfidence = 0
	} else {
		expected := map[string]int{"基本面": 7, "资金面": 5, "消息面": 1}[dimension.Name]
		if expected == 0 {
			expected = validCount
		}
		dimension.EvidenceConfidence = round2(minFloat(1, float64(validCount)/float64(maxInt(expected, 1))) * 100)
	}
	return dimension
}

func evidenceGroup(id, dimension string) string {
	groups := map[string]string{
		"revenue": "growth", "revenue_yoy": "growth", "net_profit": "growth", "profit_yoy": "growth",
		"deduct_net_profit": "profit_quality", "deduct_profit_yoy": "profit_quality", "roe": "profit_quality", "gross_margin": "profit_quality",
		"operating_cashflow": "cashflow", "operating_cashflow_ps": "cashflow",
		"debt_ratio": "balance_sheet", "current_ratio": "balance_sheet",
		"pe": "valuation", "pb": "valuation",
		"main_net": "daily_flow", "main_ratio": "daily_flow", "main_net_to_turnover": "daily_flow",
		"three_day_main_net": "continuous_flow", "five_day_main_net": "continuous_flow", "ten_day_main_net": "continuous_flow",
		"flow_price_relationship": "flow_price_divergence",
	}
	if group := groups[id]; group != "" {
		return group
	}
	if dimension == "消息面" {
		return "event"
	}
	return ""
}

func evidenceScoreWeight(id, dimension string) float64 {
	weights := map[string]float64{
		"revenue_yoy": 2, "profit_yoy": 2, "deduct_profit_yoy": 2,
		"roe": 2, "gross_margin": 2, "deduct_profit_ratio": 2,
		"operating_cashflow": 4, "operating_cashflow_ps": 4,
		"debt_ratio": 4, "pe": 1, "pb": 1,
		"main_ratio": 4, "three_day_main_net": 4, "five_day_main_net": 4,
		"ten_day_main_net": 4, "flow_price_relationship": 4,
	}
	if weight := weights[id]; weight > 0 {
		return weight
	}
	if dimension == "消息面" && id != "message_check" {
		return 5
	}
	return 0
}

func evidenceJudgmentRule(id, dimension string) string {
	rules := map[string]string{
		"revenue_yoy":             "营收同比增长为正向、下降为负向；不与利润指标重复放大。",
		"profit_yoy":              "归母净利润同比增长为正向、下降为负向。",
		"deduct_profit_yoy":       "扣非利润同比用于核对主营盈利质量；增长为正向、下降为负向。",
		"roe":                     "ROE 用于盈利效率检查，缺失不按 0 分。",
		"gross_margin":            "毛利率用于盈利质量检查，缺失或行业不适用不按 0 分。",
		"operating_cashflow":      "经营现金流为正记正向、为负记负向，并与利润质量联合观察。",
		"operating_cashflow_ps":   "每股经营现金流为正记正向、为负记负向。",
		"debt_ratio":              "资产负债率按行业模板判断，缺失或不适用不按 0 分。",
		"pe":                      "估值只使用可追溯当日 PE；不与盈利增长事实混写。",
		"pb":                      "估值只使用可追溯当日 PB；不与盈利增长事实混写。",
		"main_ratio":              "当日主力净流入占成交额比例为正记正向、为负记负向。",
		"three_day_main_net":      "近3个交易日连续资金净额合计为正记正向、为负记负向。",
		"five_day_main_net":       "近5个交易日连续资金净额合计为正记正向、为负记负向。",
		"ten_day_main_net":        "近10个交易日连续资金净额合计为正记正向、为负记负向。",
		"flow_price_relationship": "资金与价格同向决定方向；背离只按一次关系证据计分。",
	}
	if rule := rules[id]; rule != "" {
		return rule
	}
	if dimension == "消息面" {
		return "按官方公告、法定披露、权威财经媒体、普通新闻排序；同一事件合并后只计一次，未读公告正文不判断方向。"
	}
	return "该项仅作结构化事实展示，不单独贡献分数。"
}

func directionContribution(direction string, weight float64) float64 {
	switch direction {
	case "positive":
		return weight
	case "negative":
		return -weight
	default:
		return 0
	}
}

func normalizeEvidenceContributions(items []EvidenceItem, limit float64) {
	total := float64(0)
	for _, item := range items {
		if item.ScoreContribution != nil {
			total += *item.ScoreContribution
		}
	}
	if total <= limit && total >= -limit {
		return
	}
	scale := limit / total
	if total < 0 {
		scale = -limit / total
	}
	for index := range items {
		if items[index].ScoreContribution == nil {
			continue
		}
		value := round2(*items[index].ScoreContribution * scale)
		items[index].ScoreContribution = &value
	}
}

func minFloat(left, right float64) float64 {
	if left < right {
		return left
	}
	return right
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func (a *App) fetchFundamentalEvidence(ctx context.Context, asset Asset) (evidenceFetchResult, error) {
	config, err := a.dataSourceConfig("eastmoney")
	if err != nil {
		return evidenceFetchResult{}, err
	}
	if !config.Enabled {
		return evidenceFetchResult{}, errors.New("EastMoney data source is disabled")
	}
	values := url.Values{}
	values.Set("type", "RPT_F10_FINANCE_MAINFINADATA")
	values.Set("sty", "APP_F10_MAINFINADATA")
	values.Set("quoteColumns", "")
	values.Set("filter", fmt.Sprintf(`(SECUCODE="%s")`, eastMoneySecurityCode(asset)))
	values.Set("p", "1")
	values.Set("ps", "4")
	values.Set("sr", "-1")
	values.Set("st", "REPORT_DATE")
	values.Set("source", "HSF10")
	values.Set("client", "PC")
	endpoint := "https://datacenter.eastmoney.com/securities/api/data/get?" + values.Encode()
	var response struct {
		Success bool `json:"success"`
		Result  *struct {
			Data []map[string]any `json:"data"`
		} `json:"result"`
		Message string `json:"message"`
	}
	if err := a.requestJSON(ctx, http.MethodGet, endpoint, nil, map[string]string{"Referer": "https://emweb.securities.eastmoney.com/"}, &response); err != nil {
		return evidenceFetchResult{}, err
	}
	if !response.Success || response.Result == nil || len(response.Result.Data) == 0 {
		return evidenceFetchResult{}, fmt.Errorf("EastMoney fundamental response is empty: %s", response.Message)
	}
	row := response.Result.Data[0]
	dataTime := normalizeDate(str(row["REPORT_DATE"]))
	sourceURL := "https://emweb.securities.eastmoney.com/pc_hsf10/pages/index.html?type=web&code=" + strings.ToUpper(asset.Exchange) + asset.Code + "#/cwfx"
	profile := selectFundamentalProfile(asset.Industry)
	evidence := make([]EvidenceItem, 0, 10)
	metrics := map[string]float64{}
	add := func(id, label string, raw any, scale float64, unit string, direction func(float64) string) {
		if !profile.Allowed[id] {
			return
		}
		value, ok := evidenceNumeric(raw)
		if !ok {
			return
		}
		value /= scale
		metrics[id] = value
		evidenceDirection := "neutral"
		if direction != nil {
			evidenceDirection = direction(value)
		}
		evidence = append(evidence, EvidenceItem{ID: id, Dimension: "基本面", Label: label, RawValue: value, Value: formatEvidenceNumber(value), Unit: unit, Direction: evidenceDirection, Source: "EastMoney F10", SourceURL: sourceURL, DataTime: dataTime})
	}
	add("revenue", "营业收入", row["TOTALOPERATEREVE"], 100000000, "亿元", nil)
	add("revenue_yoy", "营收同比", row["TOTALOPERATEREVETZ"], 1, "%", profile.growthDirection)
	add("net_profit", "归母净利润", row["PARENTNETPROFIT"], 100000000, "亿元", nil)
	add("profit_yoy", "净利润同比", row["PARENTNETPROFITTZ"], 1, "%", profile.growthDirection)
	add("deduct_net_profit", "扣非净利润", firstAny(row, "KCFJCXSYJLR", "DEDUCTPARENTNETPROFIT"), 100000000, "亿元", nil)
	add("deduct_profit_yoy", "扣非净利润同比", firstAny(row, "KCFJCXSYJLRTZ", "DEDUCTPARENTNETPROFITTZ"), 1, "%", profile.growthDirection)
	add("operating_cashflow", "经营活动现金流净额", firstAny(row, "NETCASHOPERATE", "NETCASHOPERATEACT"), 100000000, "亿元", growthDirection)
	add("roe", "净资产收益率", row["ROEJQ"], 1, "%", func(value float64) string { return thresholdDirection(value, 10, 5) })
	add("gross_margin", "毛利率", row["XSMLL"], 1, "%", func(value float64) string { return thresholdDirection(value, 20, 10) })
	add("debt_ratio", "资产负债率", row["ZCFZL"], 1, "%", profile.debtDirection)
	add("current_ratio", "流动比率", row["LD"], 1, "", func(value float64) string { return negativeBelowDirection(value, 1) })
	add("operating_cashflow_ps", "每股经营现金流", row["MGJYXJJE"], 1, "元", growthDirection)
	add("eps", "基本每股收益", row["EPSJB"], 1, "元", growthDirection)
	if quote, ok := a.cachedQuote(asset.ID); ok && quote.TradingDay != "" {
		if quote.PE != 0 {
			evidence = append(evidence, EvidenceItem{
				ID: "pe", Dimension: "基本面", Label: "市盈率", RawValue: quote.PE, Value: formatEvidenceNumber(quote.PE),
				Direction: valuationDirection(quote.PE, 60), Source: quote.Source, SourceURL: sourceURL, DataTime: quote.TradingDay, TradingDay: quote.TradingDay, Cached: quote.Cached,
			})
		}
		if quote.PB != 0 {
			evidence = append(evidence, EvidenceItem{
				ID: "pb", Dimension: "基本面", Label: "市净率", RawValue: quote.PB, Value: formatEvidenceNumber(quote.PB),
				Direction: valuationDirection(quote.PB, 8), Source: quote.Source, SourceURL: sourceURL, DataTime: quote.TradingDay, TradingDay: quote.TradingDay, Cached: quote.Cached,
			})
		}
	}
	required := []struct {
		id    string
		label string
	}{
		{"revenue", "营业收入"}, {"net_profit", "归母净利润"}, {"deduct_net_profit", "扣非净利润"},
		{"operating_cashflow", "经营活动现金流净额"}, {"roe", "净资产收益率"},
		{"gross_margin", "毛利率"}, {"debt_ratio", "资产负债率"},
	}
	for _, metric := range required {
		if profile.Allowed[metric.id] && !containsEvidenceID(evidence, metric.id) {
			evidence = append(evidence, EvidenceItem{
				ID: metric.id, Dimension: "基本面", Label: metric.label, Value: "缺失",
				Direction: "neutral", Source: "EastMoney F10", SourceURL: sourceURL, DataTime: dataTime,
				QualityStatus: "missing",
			})
		}
	}
	if len(evidence) == 0 {
		return evidenceFetchResult{}, errors.New("EastMoney fundamental response contains no usable metrics")
	}
	summary := make([]string, 0, 4)
	for _, item := range []struct {
		id    string
		label string
	}{
		{id: "revenue_yoy", label: "营收同比"},
		{id: "profit_yoy", label: "归母净利润同比"},
		{id: "roe", label: "ROE"},
		{id: "debt_ratio", label: "资产负债率"},
	} {
		if value, ok := metrics[item.id]; ok {
			summary = append(summary, item.label+" "+formatEvidenceNumber(value)+"%")
		}
	}
	evidence = append([]EvidenceItem{{
		ID: "industry_template", Dimension: "基本面", Label: "行业分析模板", Value: profile.Name,
		Direction: "neutral", Source: "local-rule-v2", DataTime: dataTime,
	}}, evidence...)
	if len(profile.NotApplicable) > 0 {
		evidence = append(evidence, EvidenceItem{
			ID: "not_applicable_metrics", Dimension: "基本面", Label: "不适用指标",
			Value: strings.Join(profile.NotApplicable, "、") + "不纳入本行业评分", Direction: "neutral", Source: "local-rule-v2", DataTime: dataTime,
		})
	}
	conclusion := profile.Name + "；" + defaultString(str(row["REPORT_DATE_NAME"]), dataTime) + "已获取 " + strconv.Itoa(len(metrics)) + " 项可用财务指标。"
	if len(summary) > 0 {
		conclusion = profile.Name + "；" + defaultString(str(row["REPORT_DATE_NAME"]), dataTime) + "：" + strings.Join(summary, "，") + "。"
	}
	return evidenceFetchResult{
		Dimension: DimensionAnalysis{Name: "基本面", Status: EvidenceAvailable, Conclusion: conclusion, Evidence: evidence, Sources: []string{"EastMoney F10", "local-rule-v2"}, DataTime: dataTime, Methodology: profile.Name},
		TTL:       24 * time.Hour,
	}, nil
}

type fundamentalProfile struct {
	Name             string
	Allowed          map[string]bool
	NotApplicable    []string
	PositiveGrowthAt float64
	DebtNeutral      bool
}

func selectFundamentalProfile(industry string) fundamentalProfile {
	industry = strings.ToLower(strings.TrimSpace(industry))
	all := map[string]bool{
		"revenue": true, "revenue_yoy": true, "net_profit": true, "profit_yoy": true,
		"deduct_net_profit": true, "deduct_profit_yoy": true, "operating_cashflow": true,
		"roe": true, "gross_margin": true, "debt_ratio": true, "current_ratio": true,
		"operating_cashflow_ps": true, "eps": true,
	}
	profile := fundamentalProfile{Name: "通用企业模板 v2", Allowed: all, PositiveGrowthAt: 5}
	switch {
	case strings.Contains(industry, "银行"):
		profile.Name = "银行业模板 v2"
		profile.Allowed = copyMetricSet(all)
		for _, key := range []string{"gross_margin", "current_ratio", "operating_cashflow_ps"} {
			profile.Allowed[key] = false
		}
		profile.NotApplicable = []string{"毛利率", "流动比率", "每股经营现金流"}
		profile.PositiveGrowthAt = 5
		profile.DebtNeutral = true
	case strings.Contains(industry, "证券"), strings.Contains(industry, "保险"), strings.Contains(industry, "多元金融"):
		profile.Name = "非银金融模板 v2"
		profile.Allowed = copyMetricSet(all)
		for _, key := range []string{"gross_margin", "current_ratio"} {
			profile.Allowed[key] = false
		}
		profile.NotApplicable = []string{"毛利率", "流动比率"}
		profile.DebtNeutral = true
	case strings.Contains(industry, "半导体"), strings.Contains(industry, "软件"), strings.Contains(industry, "电子"), strings.Contains(industry, "计算机"), strings.Contains(industry, "医药"):
		profile.Name = "成长行业模板 v2"
		profile.PositiveGrowthAt = 10
	case strings.Contains(industry, "食品"), strings.Contains(industry, "饮料"), strings.Contains(industry, "白酒"), strings.Contains(industry, "消费"):
		profile.Name = "消费行业模板 v2"
		profile.PositiveGrowthAt = 5
	default:
		profile.Name = "制造与通用企业模板 v2"
	}
	return profile
}

func copyMetricSet(input map[string]bool) map[string]bool {
	out := make(map[string]bool, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func firstAny(row map[string]any, keys ...string) any {
	for _, key := range keys {
		if value, ok := row[key]; ok && value != nil && strings.TrimSpace(str(value)) != "" {
			return value
		}
	}
	return nil
}

func valuationDirection(value, highRisk float64) string {
	if value <= 0 || value >= highRisk {
		return "negative"
	}
	return "neutral"
}

func (profile fundamentalProfile) growthDirection(value float64) string {
	if value < 0 {
		return "negative"
	}
	if value >= profile.PositiveGrowthAt {
		return "positive"
	}
	return "neutral"
}

func (profile fundamentalProfile) debtDirection(value float64) string {
	if profile.DebtNeutral {
		return "neutral"
	}
	if value >= 70 {
		return "negative"
	}
	if value > 0 && value <= 50 {
		return "positive"
	}
	return "neutral"
}

func (a *App) fetchMoneyFlowEvidence(ctx context.Context, asset Asset) (evidenceFetchResult, error) {
	primaryCtx, cancelPrimary := context.WithTimeout(ctx, 6*time.Second)
	primary, primaryErr := a.fetchEastMoneyMoneyFlowEvidence(primaryCtx, asset)
	cancelPrimary()
	if primaryErr == nil {
		return primary, nil
	}

	fallbackCtx, cancelFallback := context.WithTimeout(ctx, 3*time.Second)
	fallback, fallbackErr := a.fetchAKShareMoneyFlowEvidence(fallbackCtx, asset)
	cancelFallback()
	if fallbackErr == nil {
		return fallback, nil
	}
	return evidenceFetchResult{}, fmt.Errorf("EastMoney funds flow: %v; AKShare/AKTools fallback: %w", primaryErr, fallbackErr)
}

func (a *App) fetchEastMoneyMoneyFlowEvidence(ctx context.Context, asset Asset) (evidenceFetchResult, error) {
	config, err := a.dataSourceConfig("eastmoney")
	if err != nil {
		return evidenceFetchResult{}, err
	}
	if !config.Enabled {
		return evidenceFetchResult{}, errors.New("EastMoney data source is disabled")
	}
	values := url.Values{}
	values.Set("lmt", "10")
	values.Set("klt", "101")
	values.Set("secid", secID(asset))
	values.Set("fields1", "f1,f2,f3,f7")
	values.Set("fields2", "f51,f52,f53,f54,f55,f56,f57,f58,f59,f60,f61,f62,f63,f64,f65")
	values.Set("ut", "b2884a393a59ad64002292a3e90d46a5")
	endpoint := "https://push2his.eastmoney.com/api/qt/stock/fflow/daykline/get?" + values.Encode()
	var response struct {
		Data *struct {
			KLines []string `json:"klines"`
		} `json:"data"`
	}
	if err := a.requestJSONHTTP1(ctx, http.MethodGet, endpoint, nil, map[string]string{"Referer": "https://data.eastmoney.com/zjlx/", "Accept-Encoding": "identity"}, &response); err != nil {
		if curlErr := requestJSONWithSystemCurl(ctx, endpoint, "https://data.eastmoney.com/zjlx/", &response); curlErr != nil {
			return evidenceFetchResult{}, fmt.Errorf("Go client: %v; curl adapter: %w", err, curlErr)
		}
	}
	if response.Data == nil || len(response.Data.KLines) == 0 {
		return evidenceFetchResult{}, errors.New("EastMoney money flow response is empty")
	}
	rows := response.Data.KLines
	points := make([]moneyFlowPoint, 0, len(rows))
	for _, raw := range rows {
		fields := strings.Split(raw, ",")
		if len(fields) <= 6 {
			continue
		}
		mainValue, mainOK := evidenceNumeric(fields[1])
		ratioValue, ratioOK := evidenceNumeric(fields[6])
		tradingDay := normalizeDate(fields[0])
		if mainOK && ratioOK && tradingDay != "" {
			points = append(points, moneyFlowPoint{Date: tradingDay, MainNet: mainValue, MainRatio: ratioValue})
		}
	}
	latest := strings.Split(rows[len(rows)-1], ",")
	if len(latest) < 13 {
		return evidenceFetchResult{}, errors.New("EastMoney money flow row is incomplete")
	}
	dataTime := normalizeDate(latest[0])
	if dataTime == "" {
		return evidenceFetchResult{}, errors.New("EastMoney money flow row has no trading day")
	}
	mainNet, mainNetOK := evidenceNumeric(latest[1])
	mainRatio, mainRatioOK := evidenceNumeric(latest[6])
	if !mainNetOK || !mainRatioOK {
		return evidenceFetchResult{}, errors.New("EastMoney money flow row is missing required main-flow fields")
	}
	superLarge, superLargeOK := evidenceNumeric(latest[5])
	large, largeOK := evidenceNumeric(latest[4])
	fiveDayMain := float64(0)
	start := len(rows) - 5
	if start < 0 {
		start = 0
	}
	for _, raw := range rows[start:] {
		fields := strings.Split(raw, ",")
		if len(fields) > 1 {
			if value, ok := evidenceNumeric(fields[1]); ok {
				fiveDayMain += value
			}
		}
	}
	sourceURL := "https://data.eastmoney.com/zjlx/" + asset.Code + ".html"
	source := "EastMoney 资金流"
	evidence := []EvidenceItem{
		moneyEvidence("main_net", "当日主力净流入", mainNet/100000000, "亿元", "资金面", source, sourceURL, dataTime),
		moneyEvidence("main_ratio", "主力净流入占比", mainRatio, "%", "资金面", source, sourceURL, dataTime),
		moneyEvidence("five_day_main_net", "近5日主力净流入合计", fiveDayMain/100000000, "亿元", "资金面", source, sourceURL, dataTime),
	}
	if superLargeOK {
		evidence = append(evidence, moneyEvidence("super_large_net", "超大单净流入", superLarge/100000000, "亿元", "资金面", source, sourceURL, dataTime))
	}
	if largeOK {
		evidence = append(evidence, moneyEvidence("large_net", "大单净流入", large/100000000, "亿元", "资金面", source, sourceURL, dataTime))
	}
	conclusion := fmt.Sprintf("%s主力净流入 %s 亿元，占比 %s%%；近5日合计 %s 亿元。",
		dataTime, formatEvidenceNumber(mainNet/100000000), formatEvidenceNumber(mainRatio), formatEvidenceNumber(fiveDayMain/100000000))
	dimension := DimensionAnalysis{Name: "资金面", Status: EvidenceAvailable, Conclusion: conclusion, Evidence: evidence, Sources: []string{source, "local-rule-v2"}, DataTime: dataTime, Methodology: "资金连续性与价格背离 v2"}
	a.enrichMoneyFlowDimension(asset, &dimension, points, sourceURL)
	return evidenceFetchResult{
		Dimension: dimension,
		TTL:       30 * time.Minute,
	}, nil
}

func (a *App) fetchAKShareMoneyFlowEvidence(ctx context.Context, asset Asset) (evidenceFetchResult, error) {
	config, err := a.dataSourceConfig("akshare")
	if err != nil {
		return evidenceFetchResult{}, err
	}
	if !config.Enabled {
		return evidenceFetchResult{}, errors.New("AKShare/AKTools data source is disabled")
	}
	market := strings.ToLower(strings.TrimSpace(asset.Exchange))
	if market != "sh" && market != "sz" && market != "bj" {
		return evidenceFetchResult{}, fmt.Errorf("AKShare funds flow does not support exchange %s", asset.Exchange)
	}
	values := url.Values{}
	values.Set("stock", asset.Code)
	values.Set("market", market)
	endpoint := strings.TrimRight(config.BaseURL, "/") + "/api/public/stock_individual_fund_flow?" + values.Encode()
	var rows []map[string]any
	if err := a.requestJSON(ctx, http.MethodGet, endpoint, nil, nil, &rows); err != nil {
		return evidenceFetchResult{}, err
	}
	result, err := buildAKShareMoneyFlowEvidence(rows, endpoint)
	if err != nil {
		return evidenceFetchResult{}, err
	}
	points := make([]moneyFlowPoint, 0, len(rows))
	for _, row := range rows {
		mainValue, mainOK := evidenceNumeric(row["主力净流入-净额"])
		ratioValue, ratioOK := evidenceNumeric(row["主力净流入-净占比"])
		if mainOK && ratioOK {
			points = append(points, moneyFlowPoint{Date: normalizeDate(str(row["日期"])), MainNet: mainValue, MainRatio: ratioValue})
		}
	}
	result.Dimension.Sources = uniqueStrings(append(result.Dimension.Sources, "local-rule-v2"))
	result.Dimension.Methodology = "资金连续性与价格背离 v2"
	a.enrichMoneyFlowDimension(asset, &result.Dimension, points, endpoint)
	return result, nil
}

func buildAKShareMoneyFlowEvidence(rows []map[string]any, sourceURL string) (evidenceFetchResult, error) {
	if len(rows) == 0 {
		return evidenceFetchResult{}, errors.New("AKShare money flow response is empty")
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return str(rows[i]["日期"]) < str(rows[j]["日期"])
	})
	latest := rows[len(rows)-1]
	dataTime := normalizeDate(str(latest["日期"]))
	if dataTime == "" {
		return evidenceFetchResult{}, errors.New("AKShare money flow row has no date")
	}
	mainNet, mainNetOK := evidenceNumeric(latest["主力净流入-净额"])
	mainRatio, mainRatioOK := evidenceNumeric(latest["主力净流入-净占比"])
	if !mainNetOK || !mainRatioOK {
		return evidenceFetchResult{}, errors.New("AKShare money flow row is missing required main-flow fields")
	}
	superLarge, superLargeOK := evidenceNumeric(latest["超大单净流入-净额"])
	large, largeOK := evidenceNumeric(latest["大单净流入-净额"])
	fiveDayMain := float64(0)
	start := len(rows) - 5
	if start < 0 {
		start = 0
	}
	for _, row := range rows[start:] {
		if value, ok := evidenceNumeric(row["主力净流入-净额"]); ok {
			fiveDayMain += value
		}
	}
	source := "AKShare/AKTools 资金流"
	evidence := []EvidenceItem{
		moneyEvidence("main_net", "当日主力净流入", mainNet/100000000, "亿元", "资金面", source, sourceURL, dataTime),
		moneyEvidence("main_ratio", "主力净流入占比", mainRatio, "%", "资金面", source, sourceURL, dataTime),
		moneyEvidence("five_day_main_net", "近5日主力净流入合计", fiveDayMain/100000000, "亿元", "资金面", source, sourceURL, dataTime),
	}
	if superLargeOK {
		evidence = append(evidence, moneyEvidence("super_large_net", "超大单净流入", superLarge/100000000, "亿元", "资金面", source, sourceURL, dataTime))
	}
	if largeOK {
		evidence = append(evidence, moneyEvidence("large_net", "大单净流入", large/100000000, "亿元", "资金面", source, sourceURL, dataTime))
	}
	conclusion := fmt.Sprintf("%s主力净流入 %s 亿元，占比 %s%%；近5日合计 %s 亿元。",
		dataTime, formatEvidenceNumber(mainNet/100000000), formatEvidenceNumber(mainRatio), formatEvidenceNumber(fiveDayMain/100000000))
	return evidenceFetchResult{
		Dimension: DimensionAnalysis{Name: "资金面", Status: EvidenceAvailable, Conclusion: conclusion, Evidence: evidence, Sources: []string{source}, DataTime: dataTime},
		TTL:       30 * time.Minute,
	}, nil
}

func evidenceNumeric(value any) (float64, bool) {
	if value == nil {
		return 0, false
	}
	if text, ok := value.(string); ok {
		text = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(text, ",", ""), "%", ""))
		if text == "" || text == "-" || strings.EqualFold(text, "null") {
			return 0, false
		}
		parsed, err := strconv.ParseFloat(text, 64)
		return parsed, err == nil
	}
	switch value.(type) {
	case float64, int, json.Number:
		return number(value), true
	default:
		return 0, false
	}
}

func (a *App) enrichMoneyFlowDimension(asset Asset, dimension *DimensionAnalysis, points []moneyFlowPoint, sourceURL string) {
	if dimension == nil || len(points) == 0 {
		return
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].Date < points[j].Date })
	if len(points) < 10 {
		dimension.QualityStatus = "insufficient_history"
		dimension.Conclusion += fmt.Sprintf(" 当前只有%d个明确交易日的资金记录，只作提示，不参与评分。", len(points))
	}
	latest := points[len(points)-1]
	sumWindow := func(days int) (float64, int, int) {
		start := len(points) - days
		if start < 0 {
			start = 0
		}
		sum, positive := float64(0), 0
		for _, point := range points[start:] {
			sum += point.MainNet
			if point.MainNet > 0 {
				positive++
			}
		}
		return sum, positive, len(points) - start
	}
	threeDay, _, threeCount := sumWindow(3)
	tenDay, positiveDays, tenCount := sumWindow(10)
	source := defaultString(firstString(dimension.Sources), "资金流") + " + local-rule-v2"
	dimension.Evidence = append(dimension.Evidence,
		moneyEvidence("three_day_main_net", fmt.Sprintf("近%d日主力净流入", threeCount), threeDay/100000000, "亿元", "资金面", source, sourceURL, latest.Date),
		moneyEvidence("ten_day_main_net", fmt.Sprintf("近%d日主力净流入", tenCount), tenDay/100000000, "亿元", "资金面", source, sourceURL, latest.Date),
		EvidenceItem{ID: "positive_flow_days", Dimension: "资金面", Label: fmt.Sprintf("近%d日净流入天数", tenCount), Value: fmt.Sprintf("%d/%d", positiveDays, tenCount), Direction: flowContinuityDirection(positiveDays, tenCount), Source: source, SourceURL: sourceURL, DataTime: latest.Date},
	)
	turnoverRatio := float64(0)
	ratioAvailable := false
	ratioSource := defaultString(firstString(dimension.Sources), "资金流")
	ratioCached := dimension.Cached
	if latest.Turnover > 0 {
		turnoverRatio = latest.MainNet / latest.Turnover * 100
		ratioAvailable = true
	} else if quote, ok := a.cachedQuote(asset.ID); ok && quote.Amount > 0 && quote.TradingDay == latest.Date {
		turnoverRatio = (latest.MainNet / 100000000) / quote.Amount * 100
		ratioAvailable = true
		ratioSource += " + " + quote.Source
		ratioCached = quote.Cached
	}
	if ratioAvailable {
		ratioID := "main_net_to_turnover"
		if !containsEvidenceID(dimension.Evidence, "main_ratio") {
			ratioID = "main_ratio"
		}
		dimension.Evidence = append(dimension.Evidence, EvidenceItem{
			ID: ratioID, Dimension: "资金面", Label: "主力净流入/成交额", RawValue: turnoverRatio, Value: formatEvidenceNumber(turnoverRatio), Unit: "%",
			Direction: growthDirection(turnoverRatio), Source: ratioSource, SourceURL: sourceURL, DataTime: latest.Date, Cached: ratioCached,
		})
	}
	priceChange, priceChangeOK := a.priceChangeForFlowWindow(asset.ID, points, 5)
	if !priceChangeOK {
		priceChange, priceChangeOK = moneyFlowPointPriceChange(points, 5)
	}
	if priceChangeOK {
		fiveDay, _, _ := sumWindow(5)
		label, direction := flowPriceRelationship(fiveDay, priceChange)
		dimension.Evidence = append(dimension.Evidence, EvidenceItem{
			ID: "flow_price_relationship", Dimension: "资金面", Label: "近5日资金/价格关系", Value: label,
			Direction: direction, Source: source, SourceURL: sourceURL, DataTime: latest.Date,
		})
		dimension.Conclusion += fmt.Sprintf(" 近%d日中%d日净流入；近5日%s。", tenCount, positiveDays, label)
	}
}

func moneyFlowPointPriceChange(points []moneyFlowPoint, days int) (float64, bool) {
	if len(points) < 2 {
		return 0, false
	}
	start := len(points) - days
	if start < 0 {
		start = 0
	}
	first, last := points[start].Close, points[len(points)-1].Close
	if first <= 0 || last <= 0 {
		return 0, false
	}
	return (last - first) / first * 100, true
}

func firstString(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func flowContinuityDirection(positiveDays, total int) string {
	if total == 0 {
		return "neutral"
	}
	if positiveDays*3 >= total*2 {
		return "positive"
	}
	if positiveDays*3 <= total {
		return "negative"
	}
	return "neutral"
}

func (a *App) priceChangeForFlowWindow(assetID string, points []moneyFlowPoint, days int) (float64, bool) {
	if len(points) == 0 {
		return 0, false
	}
	start := len(points) - days
	if start < 0 {
		start = 0
	}
	startDate, endDate := points[start].Date, points[len(points)-1].Date
	rows, err := a.db.Query(`SELECT trade_date, close FROM klines WHERE asset_id=? AND period='日线' AND trade_date BETWEEN ? AND ? ORDER BY trade_date`, assetID, startDate, endDate)
	if err != nil {
		return 0, false
	}
	defer rows.Close()
	closes := make([]float64, 0, days)
	for rows.Next() {
		var date string
		var closeValue float64
		if rows.Scan(&date, &closeValue) == nil && closeValue > 0 {
			closes = append(closes, closeValue)
		}
	}
	if len(closes) < 2 || closes[0] <= 0 {
		return 0, false
	}
	return (closes[len(closes)-1] - closes[0]) / closes[0] * 100, true
}

func flowPriceRelationship(flowNet, priceChange float64) (string, string) {
	switch {
	case flowNet > 0 && priceChange < 0:
		return fmt.Sprintf("资金净流入但价格回落 %.2f%%", priceChange), "neutral"
	case flowNet < 0 && priceChange > 0:
		return fmt.Sprintf("价格上涨 %.2f%%但资金净流出", priceChange), "negative"
	case flowNet > 0 && priceChange > 0:
		return fmt.Sprintf("资金与价格同步走强 %.2f%%", priceChange), "positive"
	case flowNet < 0 && priceChange < 0:
		return fmt.Sprintf("资金与价格同步走弱 %.2f%%", priceChange), "negative"
	default:
		return fmt.Sprintf("资金与价格方向不明确 %.2f%%", priceChange), "neutral"
	}
}

func moneyEvidence(id, label string, value float64, unit, dimension, source, sourceURL, dataTime string) EvidenceItem {
	return EvidenceItem{
		ID: id, Dimension: dimension, Label: label, RawValue: value, Value: formatEvidenceNumber(value), Unit: unit,
		Direction: growthDirection(value), Source: source, SourceURL: sourceURL, DataTime: dataTime,
	}
}

func (a *App) fetchMessageEvidence(ctx context.Context, asset Asset) (evidenceFetchResult, error) {
	type result struct {
		items  []ResearchItem
		source string
		err    error
	}
	announcementResult := result{source: "CNInfo"}
	announcementResult.items, announcementResult.err = a.fetchCNInfoAnnouncements(ctx, asset)
	newsResult := result{source: "EastMoney 新闻"}
	newsResult.items, newsResult.err = a.fetchEastMoneyNews(ctx, asset)

	successes := 0
	items := make([]ResearchItem, 0, len(announcementResult.items)+len(newsResult.items))
	sources := make([]string, 0, 2)
	errorsFound := make([]string, 0, 2)
	for _, current := range []result{announcementResult, newsResult} {
		if current.err == nil {
			successes++
			sources = append(sources, current.source)
			items = append(items, current.items...)
		} else {
			errorsFound = append(errorsFound, current.source+": "+current.err.Error())
		}
	}
	if successes == 0 {
		return evidenceFetchResult{}, errors.New(strings.Join(errorsFound, "; "))
	}
	if len(items) == 0 && successes < 2 {
		return evidenceFetchResult{}, fmt.Errorf("one message source failed, cannot confirm no events: %s", strings.Join(errorsFound, "; "))
	}
	items = curateMessageItems(asset, items)
	if len(items) == 0 && successes < 2 {
		return evidenceFetchResult{}, fmt.Errorf("one message source failed and the successful source had no high-relevance events: %s", strings.Join(errorsFound, "; "))
	}
	if len(items) > 12 {
		items = items[:12]
	}
	if err := a.persistResearchItems(items); err != nil {
		return evidenceFetchResult{}, err
	}
	if len(items) == 0 {
		now := nowString()
		return evidenceFetchResult{
			Dimension: DimensionAnalysis{
				Name: "消息面", Status: EvidenceConfirmedEmpty,
				Conclusion:  "已成功检查巨潮资讯公告和东方财富个股新闻，在查询窗口内确认无高相关事件。",
				Evidence:    []EvidenceItem{{ID: "message_check", Dimension: "消息面", Label: "事件检查", Value: "确认无高相关事件", Direction: "neutral", Source: strings.Join(sources, " + "), DataTime: now, EventType: "检查结果", Relevance: 100}},
				Sources:     append(uniqueStrings(sources), "local-rule-v2"),
				DataTime:    now,
				Methodology: "公告按法定披露视为高相关；新闻按证券代码、公司名称、行业词和事件词计算相关性，低相关内容被过滤并按标题去重。",
			},
			TTL: 30 * time.Minute,
		}, nil
	}
	evidence := make([]EvidenceItem, 0, len(items))
	for _, item := range items {
		qualityStatus := "valid"
		if item.FactStatus == "unverified" {
			qualityStatus = "unverified"
		}
		evidence = append(evidence, EvidenceItem{
			ID: item.ID, Dimension: "消息面", Label: item.EventType, RawValue: item.Title, Value: item.Title,
			Direction: researchImpactDirection(item.Impact), Source: item.Source, SourceURL: item.URL, DataTime: item.PublishedAt,
			EventType: item.EventType, Relevance: item.Relevance, DedupKey: item.DedupKey,
			SourceLevel: item.SourceLevel, FactStatus: item.FactStatus, MergedSourceCount: item.MergedSourceCount,
			QualityStatus: qualityStatus,
		})
	}
	dataTime := items[0].PublishedAt
	conclusion := fmt.Sprintf("共获取 %d 条可追溯事件，最新为“%s”；事件影响需结合公告原文和价格反应复核。", len(items), items[0].Title)
	dimension := DimensionAnalysis{
		Name: "消息面", Status: EvidenceAvailable, Conclusion: conclusion, Evidence: evidence,
		Sources: append(uniqueStrings(sources), "local-rule-v2"), DataTime: dataTime,
		Methodology: "公告按法定披露视为高相关；新闻按证券代码、公司名称、行业词和事件词计算相关性，低相关内容被过滤并按标题去重。",
	}
	if len(errorsFound) > 0 {
		dimension.Error = "部分来源失败：" + strings.Join(errorsFound, "；")
	}
	return evidenceFetchResult{Dimension: dimension, TTL: 30 * time.Minute}, nil
}

func (a *App) fetchCNInfoAnnouncements(ctx context.Context, asset Asset) ([]ResearchItem, error) {
	config, err := a.dataSourceConfig("cninfo")
	if err != nil {
		return nil, err
	}
	if !config.Enabled {
		return nil, errors.New("CNInfo data source is disabled")
	}
	orgID, err := a.cninfoOrgID(ctx, asset.Code)
	if err != nil {
		return nil, err
	}
	end := time.Now()
	start := end.AddDate(0, -3, 0)
	values := url.Values{}
	values.Set("pageNum", "1")
	values.Set("pageSize", "10")
	values.Set("column", "szse")
	values.Set("tabName", "fulltext")
	values.Set("plate", "")
	values.Set("stock", asset.Code+","+orgID)
	values.Set("searchkey", "")
	values.Set("secid", "")
	values.Set("category", "")
	values.Set("trade", "")
	values.Set("seDate", start.Format("2006-01-02")+"~"+end.Format("2006-01-02"))
	values.Set("sortName", "")
	values.Set("sortType", "")
	values.Set("isHLtitle", "true")
	var response struct {
		Announcements []struct {
			SecCode           string `json:"secCode"`
			OrgID             string `json:"orgId"`
			AnnouncementID    string `json:"announcementId"`
			AnnouncementTitle string `json:"announcementTitle"`
			AnnouncementTime  int64  `json:"announcementTime"`
			AdjunctURL        string `json:"adjunctUrl"`
		} `json:"announcements"`
	}
	headers := map[string]string{"Referer": "https://www.cninfo.com.cn/", "Content-Type": "application/x-www-form-urlencoded"}
	if err := a.requestJSON(ctx, http.MethodPost, "https://www.cninfo.com.cn/new/hisAnnouncement/query", strings.NewReader(values.Encode()), headers, &response); err != nil {
		return nil, err
	}
	items := make([]ResearchItem, 0, len(response.Announcements))
	for _, row := range response.Announcements {
		publishedAt := time.UnixMilli(row.AnnouncementTime).Format(time.RFC3339)
		link := "https://static.cninfo.com.cn/" + strings.TrimLeft(row.AdjunctURL, "/")
		title := cleanEvidenceText(row.AnnouncementTitle)
		summary := "法定信息披露公告，请打开原文核对具体事项与风险。"
		bodyRead := false
		if announcementNeedsBody(title) {
			bodyCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			if body, bodyErr := a.fetchAnnouncementPDFText(bodyCtx, link); bodyErr == nil {
				summary = truncateEvidenceText(cleanEvidenceText(body), 1800)
				bodyRead = true
			}
			cancel()
		}
		items = append(items, ResearchItem{
			ID: "cninfo-" + row.AnnouncementID, AssetID: asset.ID, Type: "公告",
			Title: title, Summary: summary, BodyRead: bodyRead,
			Impact: "待核实", URL: link, PublishedAt: publishedAt, Source: "CNInfo",
		})
	}
	return items, nil
}

func (a *App) cninfoOrgID(ctx context.Context, code string) (string, error) {
	var externalID, expiresAt string
	err := a.db.QueryRow(`SELECT external_id, expires_at FROM provider_security_mappings WHERE provider='cninfo' AND security_code=?`, code).Scan(&externalID, &expiresAt)
	if err == nil && !isExpired(expiresAt) {
		return externalID, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	var response struct {
		StockList []struct {
			Code  string `json:"code"`
			OrgID string `json:"orgId"`
		} `json:"stockList"`
	}
	if err := a.requestJSON(ctx, http.MethodGet, "https://www.cninfo.com.cn/new/data/szse_stock.json", nil, map[string]string{"Referer": "https://www.cninfo.com.cn/"}, &response); err != nil {
		return "", err
	}
	for _, item := range response.StockList {
		if item.Code != code {
			continue
		}
		now := nowString()
		expires := time.Now().Add(30 * 24 * time.Hour).Format(time.RFC3339)
		_, saveErr := a.db.Exec(`
			INSERT INTO provider_security_mappings(provider, security_code, external_id, fetched_at, expires_at)
			VALUES('cninfo',?,?,?,?)
			ON CONFLICT(provider, security_code) DO UPDATE SET external_id=excluded.external_id, fetched_at=excluded.fetched_at, expires_at=excluded.expires_at`,
			code, item.OrgID, now, expires)
		if saveErr != nil {
			return "", saveErr
		}
		return item.OrgID, nil
	}
	return "", fmt.Errorf("CNInfo orgId not found for %s", code)
}

func (a *App) fetchEastMoneyNews(ctx context.Context, asset Asset) ([]ResearchItem, error) {
	config, err := a.dataSourceConfig("eastmoney")
	if err != nil {
		return nil, err
	}
	if !config.Enabled {
		return nil, errors.New("EastMoney data source is disabled")
	}
	inner := map[string]any{
		"uid": "", "keyword": asset.Code, "type": []string{"cmsArticleWebOld"},
		"client": "web", "clientType": "web", "clientVersion": "curr",
		"param": map[string]any{"cmsArticleWebOld": map[string]any{
			"searchScope": "default", "sort": "default", "pageIndex": 1, "pageSize": 10, "preTag": "", "postTag": "",
		}},
	}
	param, _ := json.Marshal(inner)
	values := url.Values{}
	values.Set("cb", "callback")
	values.Set("param", string(param))
	endpoint := "https://search-api-web.eastmoney.com/search/jsonp?" + values.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Referer", "https://so.eastmoney.com/news/s?keyword="+url.QueryEscape(asset.Code))
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("EastMoney news http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(body))
	if !strings.HasPrefix(text, "callback(") || !strings.HasSuffix(text, ")") {
		return nil, errors.New("EastMoney news returned invalid JSONP")
	}
	var response struct {
		Code   int `json:"code"`
		Result struct {
			Rows []struct {
				Date      string `json:"date"`
				Code      string `json:"code"`
				Title     string `json:"title"`
				Content   string `json:"content"`
				MediaName string `json:"mediaName"`
				URL       string `json:"url"`
			} `json:"cmsArticleWebOld"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(text, "callback("), ")")), &response); err != nil {
		return nil, err
	}
	if response.Code != 0 {
		return nil, fmt.Errorf("EastMoney news response code %d", response.Code)
	}
	items := make([]ResearchItem, 0, len(response.Result.Rows))
	for _, row := range response.Result.Rows {
		publishedAt := row.Date
		if parsed, parseErr := time.ParseInLocation("2006-01-02 15:04:05", row.Date, time.Local); parseErr == nil {
			publishedAt = parsed.Format(time.RFC3339)
		}
		items = append(items, ResearchItem{
			ID: "eastmoney-news-" + row.Code, AssetID: asset.ID, Type: "新闻",
			Title: cleanEvidenceText(row.Title), Summary: truncateEvidenceText(cleanEvidenceText(row.Content), 180),
			Impact: "待核实", URL: row.URL, PublishedAt: publishedAt, Source: defaultString(row.MediaName, "EastMoney 新闻"),
		})
	}
	return items, nil
}

func (a *App) persistResearchItems(items []ResearchItem) error {
	if len(items) == 0 {
		return nil
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, item := range items {
		_, err = tx.Exec(`
			INSERT INTO research_items(id, asset_id, type, title, summary, impact, url, published_at, source, event_type, relevance, dedup_key)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET
			  title=excluded.title,
			  summary=excluded.summary,
			  impact=excluded.impact,
			  url=excluded.url,
			  published_at=excluded.published_at,
			  source=excluded.source,
			  event_type=excluded.event_type,
			  relevance=excluded.relevance,
			  dedup_key=excluded.dedup_key`,
			item.ID, item.AssetID, item.Type, item.Title, item.Summary, item.Impact, item.URL, item.PublishedAt, item.Source, item.EventType, item.Relevance, item.DedupKey)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (a *App) requestJSON(ctx context.Context, method, endpoint string, body io.Reader, headers map[string]string, target any) error {
	return a.requestJSONWithClient(ctx, a.client, method, endpoint, body, headers, target)
}

func (a *App) requestJSONHTTP1(ctx context.Context, method, endpoint string, body io.Reader, headers map[string]string, target any) error {
	if body != nil {
		return errors.New("HTTP/1 retry helper only supports bodyless requests")
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		dialer := &net.Dialer{Timeout: a.client.Timeout, KeepAlive: -1}
		client := &http.Client{
			Timeout: a.client.Timeout,
			Transport: &http.Transport{
				ForceAttemptHTTP2: false,
				DisableKeepAlives: true,
				DialContext: func(ctx context.Context, _, address string) (net.Conn, error) {
					return dialer.DialContext(ctx, "tcp4", address)
				},
			},
		}
		lastErr = a.requestJSONWithClient(ctx, client, method, endpoint, nil, headers, target)
		if lastErr == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		time.Sleep(time.Duration(attempt+1) * 150 * time.Millisecond)
	}
	return lastErr
}

func (a *App) requestJSONWithClient(ctx context.Context, client *http.Client, method, endpoint string, body io.Reader, headers map[string]string, target any) error {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/124 Safari/537.36")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	req.Close = true
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("provider http %d", resp.StatusCode)
	}
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 8<<20))
	decoder.UseNumber()
	return decoder.Decode(target)
}

func requestJSONWithSystemCurl(ctx context.Context, endpoint, referer string, target any) error {
	curlPath := "/usr/bin/curl"
	if _, err := exec.LookPath(curlPath); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, curlPath,
		"-fsSL",
		"--max-time", "8",
		"-H", "Accept: application/json, text/plain, */*",
		"-H", "User-Agent: Mozilla/5.0",
		"-H", "Referer: "+referer,
		endpoint,
	)
	output, err := cmd.Output()
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(strings.NewReader(string(output)))
	decoder.UseNumber()
	return decoder.Decode(target)
}

func eastMoneySecurityCode(asset Asset) string {
	exchange := strings.ToUpper(strings.TrimSpace(asset.Exchange))
	if exchange == "" {
		if strings.HasPrefix(asset.Code, "6") {
			exchange = "SH"
		} else {
			exchange = "SZ"
		}
	}
	return asset.Code + "." + exchange
}

func formatEvidenceNumber(value float64) string {
	return strconv.FormatFloat(round2(value), 'f', -1, 64)
}

func growthDirection(value float64) string {
	if value > 0 {
		return "positive"
	}
	if value < 0 {
		return "negative"
	}
	return "neutral"
}

func thresholdDirection(value, positiveAt, negativeBelow float64) string {
	if value >= positiveAt {
		return "positive"
	}
	if value < negativeBelow {
		return "negative"
	}
	return "neutral"
}

func inverseThresholdDirection(value, positiveBelow, negativeAbove float64) string {
	if value <= positiveBelow {
		return "positive"
	}
	if value >= negativeAbove {
		return "negative"
	}
	return "neutral"
}

func negativeAboveDirection(value, threshold float64) string {
	if value > threshold {
		return "negative"
	}
	return "neutral"
}

func negativeBelowDirection(value, threshold float64) string {
	if value < threshold {
		return "negative"
	}
	return "neutral"
}

func cleanEvidenceText(value string) string {
	replacer := strings.NewReplacer("<em>", "", "</em>", "", "\r", " ", "\n", " ", "\u3000", " ")
	return strings.Join(strings.Fields(html.UnescapeString(replacer.Replace(value))), " ")
}

func truncateEvidenceText(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max]) + "..."
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}
