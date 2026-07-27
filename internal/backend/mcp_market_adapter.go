package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

func (a *App) searchMCPAssets(ctx context.Context, keyword, market string) ([]Asset, error) {
	result, err := a.QueryMCP(ctx, MCPQueryRequest{Operation: "search", Keyword: keyword})
	if err != nil {
		return nil, err
	}
	objects := mcpPayloadObjects(result.Payload)
	assets := []Asset{}
	for _, object := range objects {
		code := mcpString(object, "code", "stock_code", "security_code", "symbol", "dm")
		name := mcpString(object, "name", "stock_name", "security_name", "mc")
		if code == "" || name == "" {
			continue
		}
		exchange := strings.ToUpper(mcpString(object, "exchange", "market", "exchange_code"))
		code = strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(code), "sh"), "sz")
		code = strings.ToUpper(code)
		if exchange == "" || exchange == "A股" {
			exchange = inferChinaExchange(code)
		}
		assetMarket := market
		if assetMarket == "" {
			assetMarket = marketForExchange(exchange, code)
		}
		asset := Asset{ID: code + "." + exchange, Code: code, Name: name, Market: assetMarket, Exchange: exchange, Industry: mcpString(object, "industry", "hy")}
		if validationErr := validateCatalogAsset(asset); validationErr != nil {
			continue
		}
		assets = appendAssetIfMissing(assets, asset)
	}
	return assets, nil
}

func inferChinaExchange(code string) string {
	if strings.HasPrefix(code, "6") {
		return "SH"
	}
	if strings.HasPrefix(code, "4") || strings.HasPrefix(code, "8") || strings.HasPrefix(code, "92") {
		return "BJ"
	}
	return "SZ"
}

func marketForExchange(exchange, code string) string {
	switch strings.ToUpper(exchange) {
	case "HK":
		return "港股"
	case "US", "NASDAQ", "NYSE":
		return "美股"
	case "SH", "SZ", "BJ":
		if strings.HasPrefix(code, "5") || strings.HasPrefix(code, "15") || strings.HasPrefix(code, "16") {
			return "ETF"
		}
		return "A股"
	default:
		return "A股"
	}
}

func (a *App) fetchMCPQuotes(ctx context.Context, assets []Asset) (map[string]Quote, error) {
	ids := make([]string, 0, len(assets))
	byCode := map[string]Asset{}
	for _, asset := range assets {
		ids = append(ids, asset.ID)
		byCode[strings.ToUpper(asset.Code)] = asset
	}
	result, err := a.QueryMCP(ctx, MCPQueryRequest{Operation: "quotes", AssetIDs: ids})
	if err != nil {
		return nil, err
	}
	var cachedBatch QuoteBatchResult
	if json.Unmarshal(result.Payload, &cachedBatch) == nil && len(cachedBatch.Quotes) > 0 {
		return cachedBatch.Quotes, nil
	}
	objects := mcpPayloadObjects(result.Payload)
	quotes := map[string]Quote{}
	now := result.FetchedAt
	if now == "" {
		now = nowString()
	}
	for _, object := range objects {
		code := strings.ToUpper(strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(mcpString(object, "code", "stock_code", "security_code", "symbol")), "sh"), "sz"))
		asset, ok := byCode[code]
		if !ok && len(assets) == 1 {
			asset, ok = assets[0], true
		}
		price, priceOK := mcpNumber(object, "price", "current", "last", "close", "zxj")
		if !ok || !priceOK || price <= 0 {
			continue
		}
		changePercent, _ := mcpNumber(object, "change_percent", "changepercent", "pct_chg", "zdf")
		change, _ := mcpNumber(object, "change", "zd")
		high, _ := mcpNumber(object, "high", "high_price", "zgj")
		low, _ := mcpNumber(object, "low", "low_price", "zdj")
		open, _ := mcpNumber(object, "open", "open_price", "kpj")
		prevClose, _ := mcpNumber(object, "prev_close", "preclose", "last_close", "zsp")
		amount, _ := mcpNumber(object, "amount", "turnover_amount", "cje")
		turnover, _ := mcpNumber(object, "turnover", "turnover_rate", "hsl")
		pe, _ := mcpNumber(object, "pe", "pe_ttm", "pettm")
		pb, _ := mcpNumber(object, "pb", "pb_mrq")
		tradingDay := normalizeDate(mcpString(object, "date", "trade_date", "trading_day", "time"))
		if tradingDay == "" {
			tradingDay = time.Now().Format("2006-01-02")
		}
		quotes[asset.ID] = Quote{AssetID: asset.ID, Price: price, Open: open, PrevClose: prevClose, Change: change,
			ChangePercent: changePercent, High: high, Low: low, Amount: normalizeQuoteAmount(amount), Turnover: turnover, PE: pe, PB: pb,
			Source: result.Source, FetchedAt: now, TradingDay: tradingDay, Cached: result.Cached, CacheExpireAt: time.Now().Add(30 * time.Second).Format(time.RFC3339)}
	}
	if len(quotes) == 0 {
		return nil, errors.New("MCP quote payload contained no usable quote rows")
	}
	return quotes, nil
}

func normalizeQuoteAmount(value float64) float64 {
	if value > 1000000 {
		return round2(value / 100000000)
	}
	return value
}

func (a *App) fetchMCPKLines(ctx context.Context, asset Asset, period, start, end string) ([]KLine, error) {
	result, err := a.QueryMCP(ctx, MCPQueryRequest{Operation: "kline", AssetID: asset.ID, Period: period, Start: start, End: end})
	if err != nil {
		return nil, err
	}
	var cached []KLine
	if json.Unmarshal(result.Payload, &cached) == nil && len(cached) > 0 && cached[0].AssetID != "" {
		return cached, nil
	}
	objects := mcpPayloadObjects(result.Payload)
	rows := []KLine{}
	now := defaultString(result.FetchedAt, nowString())
	for _, object := range objects {
		date := normalizeDate(mcpString(object, "date", "trade_date", "datetime", "time", "day"))
		open, openOK := mcpNumber(object, "open", "open_price", "kp")
		closeValue, closeOK := mcpNumber(object, "close", "price", "close_price", "sp")
		high, highOK := mcpNumber(object, "high", "high_price", "zg")
		low, lowOK := mcpNumber(object, "low", "low_price", "zd")
		if date == "" || !openOK || !closeOK || !highOK || !lowOK {
			continue
		}
		volume, _ := mcpNumber(object, "volume", "vol", "cjl")
		amount, _ := mcpNumber(object, "amount", "turnover_amount", "cje")
		rows = append(rows, KLine{AssetID: asset.ID, Date: date, Open: open, Close: closeValue, High: high, Low: low,
			Volume: volume, Amount: normalizeQuoteAmount(amount), Source: result.Source, FetchedAt: now, TradingDay: date,
			Cached: result.Cached, CacheExpireAt: time.Now().Add(30 * time.Minute).Format(time.RFC3339)})
	}
	if len(rows) == 0 {
		return nil, errors.New("MCP K-line payload contained no usable rows")
	}
	sortKLines(rows)
	return rows, nil
}

func sortKLines(rows []KLine) {
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0 && rows[j].Date < rows[j-1].Date; j-- {
			rows[j], rows[j-1] = rows[j-1], rows[j]
		}
	}
}

func (a *App) fetchFundamentalEvidenceWithMCP(ctx context.Context, asset Asset) (evidenceFetchResult, error) {
	primary, primaryErr := a.fetchFundamentalEvidence(ctx, asset)
	if primaryErr == nil {
		return primary, nil
	}
	result, err := a.QueryMCP(ctx, MCPQueryRequest{Operation: "fundamentals", AssetID: asset.ID})
	if err != nil {
		return evidenceFetchResult{}, fmt.Errorf("EastMoney: %v; MCP: %w", primaryErr, err)
	}
	return buildMCPDimension("基本面", result, []mcpEvidenceMetric{
		{ID: "pe", Label: "市盈率", Aliases: []string{"pe", "pe_ttm", "pettm"}},
		{ID: "pb", Label: "市净率", Aliases: []string{"pb", "pb_mrq"}},
		{ID: "roe", Label: "净资产收益率", Unit: "%", Aliases: []string{"roe", "roejq"}},
		{ID: "revenue_yoy", Label: "营收同比", Unit: "%", Aliases: []string{"revenue_yoy", "totaloperaterevetz"}},
		{ID: "profit_yoy", Label: "净利润同比", Unit: "%", Aliases: []string{"profit_yoy", "parentnetprofittz"}},
	})
}

func (a *App) fetchMoneyFlowEvidenceWithMCP(ctx context.Context, asset Asset) (evidenceFetchResult, error) {
	primary, primaryErr := a.fetchMoneyFlowEvidence(ctx, asset)
	if primaryErr == nil {
		return primary, nil
	}
	result, err := a.fetchMCPMoneyFlowHistory(ctx, asset, time.Now(), a.QueryMCP)
	if err != nil {
		return evidenceFetchResult{}, fmt.Errorf("existing money-flow sources: %v; MCP: %w", primaryErr, err)
	}
	return result, nil
}

type mcpMoneyFlowQuery func(context.Context, MCPQueryRequest) (MCPQueryResult, error)

func (a *App) fetchMCPMoneyFlowHistory(ctx context.Context, asset Asset, endTime time.Time, query mcpMoneyFlowQuery) (evidenceFetchResult, error) {
	windows := []int{45, 90, 180}
	end := endTime.Format("2006-01-02")
	var lastPartial *evidenceFetchResult
	for index, days := range windows {
		result, err := query(ctx, MCPQueryRequest{
			Operation: "money_flow",
			AssetID:   asset.ID,
			Start:     endTime.AddDate(0, 0, -days).Format("2006-01-02"),
			End:       end,
		})
		if err != nil {
			if lastPartial != nil {
				lastPartial.Dimension.Error = fmt.Sprintf("扩展至%d天时请求失败：%v", days, err)
				lastPartial.Dimension.Conclusion += " 扩展历史请求失败，保留最近一次真实结果；历史证据仍不足，不参与评分。"
				return *lastPartial, nil
			}
			return evidenceFetchResult{}, err
		}
		built, buildErr := a.buildMCPMoneyFlowEvidence(asset, result)
		if buildErr != nil {
			if !strings.Contains(buildErr.Error(), "no dated daily rows") {
				return evidenceFetchResult{}, buildErr
			}
			source := defaultString(result.Source, "MCP 资金源")
			built = evidenceFetchResult{
				Dimension: DimensionAnalysis{
					Name:          "资金面",
					Status:        EvidenceAvailable,
					Conclusion:    "已连接" + source + "，但当前窗口没有返回带明确交易日的逐日资金明细；仅展示连接状态，不参与评分。",
					Evidence:      []EvidenceItem{},
					Sources:       []string{source},
					Cached:        result.Cached,
					Methodology:   "MCP 连续交易日资金证据 v1",
					QualityStatus: "insufficient_history",
				},
				TTL: mcpTTL("money_flow"),
			}
		}
		if built.Dimension.QualityStatus != "insufficient_history" {
			if index > 0 {
				built.Dimension.Conclusion += fmt.Sprintf(" 首次45天历史不足，已自动扩展至%d天。", days)
			}
			return built, nil
		}
		lastPartial = &built
		if index == len(windows)-1 {
			built.Dimension.Conclusion += " 已自动扩展至最多180天，仍不足10个明确交易日；保持禁评。"
			return built, nil
		}
	}
	return evidenceFetchResult{}, errors.New("MCP money-flow history returned no usable evidence")
}

func (a *App) buildMCPMoneyFlowEvidence(asset Asset, result MCPQueryResult) (evidenceFetchResult, error) {
	type datedFlow struct {
		point      moneyFlowPoint
		superLarge float64
	}
	byDate := map[string]datedFlow{}
	var summaryObject map[string]any
	for _, object := range mcpPayloadObjects(result.Payload) {
		date := normalizeDate(mcpString(object, "date", "EndDate", "trade_date", "trading_day"))
		mainNet, mainNetOK := mcpNumber(object, "MainNetFlow", "main_net", "main_force_net", "main_net_flow")
		if date == "" || !mainNetOK {
			continue
		}
		mainRatio, _ := mcpNumber(object, "main_ratio", "main_net_ratio", "mainforce_ratio")
		closeValue, _ := mcpNumber(object, "ClosePrice", "close", "close_price")
		turnover, _ := mcpNumber(object, "TurnoverAmount", "amount", "turnover_amount")
		if turnover <= 0 {
			mainIn, mainInOK := mcpNumber(object, "MainInFlow", "main_in_flow")
			retailIn, retailInOK := mcpNumber(object, "RetailInFlow", "retail_in_flow")
			if mainInOK && retailInOK {
				turnover = mainIn + retailIn
			}
		}
		superLarge, _ := mcpNumber(object, "JumboNetFlow", "super_large_net", "jumbo_net_flow")
		byDate[date] = datedFlow{point: moneyFlowPoint{Date: date, MainNet: mainNet, MainRatio: mainRatio, Close: closeValue, Turnover: turnover}, superLarge: superLarge}
		if summaryObject == nil || date >= normalizeDate(mcpString(summaryObject, "date", "EndDate", "trade_date", "trading_day")) {
			summaryObject = object
		}
	}
	if len(byDate) == 0 {
		return evidenceFetchResult{}, errors.New("MCP money-flow payload contained no dated daily rows")
	}
	dates := make([]string, 0, len(byDate))
	for date := range byDate {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	points := make([]moneyFlowPoint, 0, len(dates))
	for _, date := range dates {
		points = append(points, byDate[date].point)
	}
	latest := byDate[dates[len(dates)-1]]
	source := result.Source
	evidence := []EvidenceItem{
		moneyEvidence("main_net", "当日主力净流入", latest.point.MainNet/100000000, "亿元", "资金面", source, "", latest.point.Date),
	}
	if latest.point.MainRatio != 0 {
		evidence = append(evidence, moneyEvidence("main_ratio", "主力净流入占成交额比例", latest.point.MainRatio, "%", "资金面", source, "", latest.point.Date))
	}
	if latest.superLarge != 0 {
		evidence = append(evidence, moneyEvidence("super_large_net", "超大单净流入", latest.superLarge/100000000, "亿元", "资金面", source, "", latest.point.Date))
	}
	fiveStart := len(points) - 5
	if fiveStart < 0 {
		fiveStart = 0
	}
	fiveDayMain := float64(0)
	for _, point := range points[fiveStart:] {
		fiveDayMain += point.MainNet
	}
	evidence = append(evidence, moneyEvidence("five_day_main_net", fmt.Sprintf("近%d日主力净流入", len(points)-fiveStart), fiveDayMain/100000000, "亿元", "资金面", source, "", latest.point.Date))

	dimension := DimensionAnalysis{
		Name: "资金面", Status: EvidenceAvailable,
		Conclusion: fmt.Sprintf("已连接%s，读取到%d个带交易日的连续资金明细，最新交易日%s。", source, len(points), latest.point.Date),
		Evidence:   evidence, Sources: []string{source}, DataTime: latest.point.Date,
		Cached: result.Cached, Methodology: "MCP 连续交易日资金证据 v1",
	}
	if len(points) == 1 && summaryObject != nil {
		for _, summary := range []struct {
			id, label string
			aliases   []string
		}{
			{"five_day_main_net_summary", "上游5日汇总（非连续明细）", []string{"MainNetFlow5D", "main_net_flow_5d"}},
			{"ten_day_main_net_summary", "上游10日汇总（非连续明细）", []string{"MainNetFlow10D", "main_net_flow_10d"}},
		} {
			if value, ok := mcpNumber(summaryObject, summary.aliases...); ok {
				item := moneyEvidence(summary.id, summary.label, value/100000000, "亿元", "资金面", source, "", latest.point.Date)
				item.QualityStatus = "summary_only"
				evidence = append(evidence, item)
			}
		}
		dimension.Evidence = evidence
		dimension.QualityStatus = "insufficient_history"
		dimension.Conclusion = "已连接" + source + "，但上游只返回当日及5/10日汇总，没有可核验的连续交易日明细；仅展示，不参与评分。"
		return evidenceFetchResult{Dimension: dimension, TTL: mcpTTL("money_flow")}, nil
	}
	a.enrichMoneyFlowDimension(asset, &dimension, points, "")
	return evidenceFetchResult{Dimension: dimension, TTL: mcpTTL("money_flow")}, nil
}

type mcpEvidenceMetric struct {
	ID      string
	Label   string
	Unit    string
	Aliases []string
	Scale   float64
}

func buildMCPDimension(name string, result MCPQueryResult, metrics []mcpEvidenceMetric) (evidenceFetchResult, error) {
	objects := mcpPayloadObjects(result.Payload)
	evidence := []EvidenceItem{}
	dataTime := ""
	for _, object := range objects {
		if dataTime == "" {
			dataTime = normalizeDate(mcpString(object, "date", "report_date", "trade_date", "trading_day", "EndDate", "end_date", "time"))
		}
		for _, metric := range metrics {
			value, ok := mcpNumber(object, metric.Aliases...)
			if !ok || containsEvidenceID(evidence, metric.ID) {
				continue
			}
			if metric.Scale > 0 && math.Abs(value) > metric.Scale/100 {
				value /= metric.Scale
			}
			evidence = append(evidence, EvidenceItem{ID: metric.ID, Dimension: name, Label: metric.Label, Value: formatEvidenceNumber(value), Unit: metric.Unit,
				Direction: growthDirection(value), Source: result.Source, DataTime: dataTime, Cached: result.Cached})
		}
	}
	if len(evidence) == 0 {
		return evidenceFetchResult{}, fmt.Errorf("MCP %s payload contained no supported evidence metrics", name)
	}
	if name == "资金面" && normalizeDate(dataTime) == "" {
		return evidenceFetchResult{}, errors.New("MCP money-flow payload has no explicit trading day")
	}
	if dataTime == "" {
		dataTime = result.FetchedAt
	}
	return evidenceFetchResult{Dimension: DimensionAnalysis{Name: name, Status: EvidenceAvailable,
		Conclusion: fmt.Sprintf("从%s获取 %d 项可追溯指标；与其他来源冲突的事实不会自动覆盖原值。", result.Source, len(evidence)),
		Evidence:   evidence, Sources: []string{result.Source}, DataTime: dataTime, Cached: result.Cached, Methodology: "MCP read-only evidence v1"}, TTL: mcpTTL(mapDimensionOperation(name))}, nil
}

func mapDimensionOperation(name string) string {
	if name == "资金面" {
		return "money_flow"
	}
	return "fundamentals"
}

func containsEvidenceID(items []EvidenceItem, id string) bool {
	for _, item := range items {
		if item.ID == id {
			return true
		}
	}
	return false
}

func (a *App) fetchMessageEvidenceWithMCP(ctx context.Context, asset Asset) (evidenceFetchResult, error) {
	primary, primaryErr := a.fetchMessageEvidence(ctx, asset)
	if primaryErr == nil {
		return primary, nil
	}
	items := []ResearchItem{}
	errorsFound := []string{primaryErr.Error()}
	for _, operation := range []string{"announcements", "news"} {
		result, err := a.QueryMCP(ctx, MCPQueryRequest{Operation: operation, AssetID: asset.ID})
		if err != nil {
			errorsFound = append(errorsFound, operation+": "+err.Error())
			continue
		}
		items = append(items, mcpResearchItems(asset, operation, result)...)
	}
	items = curateMessageItems(asset, items)
	if len(items) == 0 {
		return evidenceFetchResult{}, errors.New(strings.Join(errorsFound, "; "))
	}
	if len(items) > 12 {
		items = items[:12]
	}
	_ = a.persistResearchItems(items)
	evidence := make([]EvidenceItem, 0, len(items))
	for _, item := range items {
		qualityStatus := "valid"
		if item.FactStatus == "unverified" {
			qualityStatus = "unverified"
		}
		evidence = append(evidence, EvidenceItem{ID: item.ID, Dimension: "消息面", Label: item.EventType, RawValue: item.Title, Value: item.Title,
			Direction: researchImpactDirection(item.Impact), Source: item.Source, SourceURL: item.URL, DataTime: item.PublishedAt,
			EventType: item.EventType, Relevance: item.Relevance, DedupKey: item.DedupKey,
			SourceLevel: item.SourceLevel, FactStatus: item.FactStatus, MergedSourceCount: item.MergedSourceCount, QualityStatus: qualityStatus})
	}
	return evidenceFetchResult{Dimension: DimensionAnalysis{Name: "消息面", Status: EvidenceAvailable,
		Conclusion: fmt.Sprintf("现有消息源失败后，从只读 MCP 获取 %d 条高相关事件。", len(items)), Evidence: evidence,
		Sources: researchSources(items), DataTime: items[0].PublishedAt, Methodology: "MCP read-only message evidence v1"}, TTL: 2 * time.Hour}, nil
}

func mcpResearchItems(asset Asset, operation string, result MCPQueryResult) []ResearchItem {
	items := []ResearchItem{}
	typeName := "新闻"
	if operation == "announcements" {
		typeName = "公告"
	}
	for index, object := range mcpPayloadObjects(result.Payload) {
		title := mcpString(object, "title", "name", "headline", "notice_title", "news_title")
		if title == "" {
			continue
		}
		publishedAt := mcpString(object, "published_at", "publish_time", "date", "time")
		urlValue := mcpString(object, "url", "link", "source_url")
		items = append(items, ResearchItem{ID: fmt.Sprintf("mcp-%s-%s-%d", result.Provider, operation, index), AssetID: asset.ID,
			Type: typeName, EventType: classifyResearchEvent(title), Title: title, Summary: mcpString(object, "summary", "content", "description"),
			Impact: classifyResearchImpact(title), URL: urlValue, Source: result.Source, PublishedAt: publishedAt, Relevance: 80})
	}
	return items
}

func researchSources(items []ResearchItem) []string {
	values := []string{}
	for _, item := range items {
		values = append(values, item.Source)
	}
	return uniqueStrings(values)
}

func mcpPayloadObjects(payload json.RawMessage) []map[string]any {
	var value any
	if json.Unmarshal(payload, &value) != nil {
		return nil
	}
	objects := []map[string]any{}
	collectMCPObjects(value, &objects)
	return objects
}

func collectMCPObjects(value any, objects *[]map[string]any) {
	switch typed := value.(type) {
	case map[string]any:
		*objects = append(*objects, typed)
		for _, child := range typed {
			collectMCPObjects(child, objects)
		}
	case []any:
		for _, child := range typed {
			collectMCPObjects(child, objects)
		}
	}
}

func mcpString(object map[string]any, aliases ...string) string {
	for key, value := range object {
		for _, alias := range aliases {
			if normalizeMCPField(key) == normalizeMCPField(alias) {
				return strings.TrimSpace(str(value))
			}
		}
	}
	return ""
}

func mcpNumber(object map[string]any, aliases ...string) (float64, bool) {
	for key, value := range object {
		for _, alias := range aliases {
			if normalizeMCPField(key) == normalizeMCPField(alias) {
				return evidenceNumeric(value)
			}
		}
	}
	return 0, false
}

func normalizeMCPField(value string) string {
	return strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.ToLower(value))
}
