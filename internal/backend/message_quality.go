package backend

import (
	"fmt"
	"hash/fnv"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const minimumNewsRelevance = 60

func curateMessageItems(asset Asset, items []ResearchItem) []ResearchItem {
	curated := make([]ResearchItem, 0, len(items))
	for _, item := range items {
		// The title names the disclosed event. Body text often includes generic
		// risk warnings and must not change a forecast or reduction into a
		// separate "risk" event.
		item.EventType = classifyResearchEvent(item.Title)
		if item.EventType == "其他" {
			item.EventType = classifyResearchEvent(item.Title + " " + item.Summary)
		}
		item.Relevance = researchRelevance(asset, item)
		item.SourceLevel = researchSourceLevel(item)
		item.FactStatus = researchFactStatus(item)
		item.DedupKey = researchDedupKey(item)
		item.Impact = classifyResearchItemImpact(item)
		item.MergedSourceCount = 1
		if item.Type != "公告" && item.Relevance < minimumNewsRelevance {
			continue
		}
		curated = append(curated, item)
	}

	// Source hierarchy is fixed: official announcement > statutory disclosure >
	// authoritative financial media > ordinary news.
	sort.SliceStable(curated, func(i, j int) bool {
		if researchSourceRank(curated[i].SourceLevel) != researchSourceRank(curated[j].SourceLevel) {
			return researchSourceRank(curated[i].SourceLevel) > researchSourceRank(curated[j].SourceLevel)
		}
		if curated[i].Relevance != curated[j].Relevance {
			return curated[i].Relevance > curated[j].Relevance
		}
		return curated[i].PublishedAt > curated[j].PublishedAt
	})
	seen := make(map[string]int, len(curated))
	deduplicated := make([]ResearchItem, 0, len(curated))
	for _, item := range curated {
		if index, exists := seen[item.DedupKey]; exists {
			deduplicated[index].MergedSourceCount++
			continue
		}
		seen[item.DedupKey] = len(deduplicated)
		deduplicated = append(deduplicated, item)
	}
	sort.SliceStable(deduplicated, func(i, j int) bool {
		return deduplicated[i].PublishedAt > deduplicated[j].PublishedAt
	})
	return deduplicated
}

func classifyResearchEvent(text string) string {
	text = strings.ToLower(cleanEvidenceText(text))
	categories := []struct {
		name     string
		keywords []string
	}{
		{"监管与风险", []string{"立案", "处罚", "问询", "监管", "退市", "诉讼", "仲裁", "风险提示", "违约"}},
		{"并购重组", []string{"并购", "重组", "收购", "资产置换", "控制权变更"}},
		{"业绩与财报", []string{"业绩", "年报", "季报", "半年报", "预告", "快报", "营收", "净利润", "扭亏"}},
		{"增减持", []string{"增持", "减持", "持股变动"}},
		{"回购", []string{"回购"}},
		{"分红", []string{"分红", "派息", "权益分派", "利润分配"}},
		{"订单与经营", []string{"中标", "订单", "合同", "项目", "产销", "经营数据"}},
		{"融资与股权", []string{"定增", "增发", "配股", "可转债", "股权激励", "股份发行"}},
		{"人事与治理", []string{"董事", "监事", "高管", "任职", "辞职", "独立董事"}},
	}
	for _, category := range categories {
		if containsAnyTerm(text, category.keywords...) {
			return category.name
		}
	}
	return "其他"
}

func researchRelevance(asset Asset, item ResearchItem) int {
	if item.Type == "公告" || strings.EqualFold(item.Source, "CNInfo") {
		return 100
	}
	text := strings.ToLower(cleanEvidenceText(item.Title + " " + item.Summary))
	score := 25
	if asset.Code != "" && strings.Contains(text, strings.ToLower(asset.Code)) {
		score += 30
	}
	if asset.Name != "" && strings.Contains(text, strings.ToLower(asset.Name)) {
		score += 45
	} else if alias := companyAlias(asset.Name); len([]rune(alias)) >= 4 && strings.Contains(text, strings.ToLower(alias)) {
		score += 35
	}
	if industry := strings.TrimSpace(asset.Industry); len([]rune(industry)) >= 2 && strings.Contains(text, strings.ToLower(industry)) {
		score += 10
	}
	if classifyResearchEvent(text) != "其他" {
		score += 10
	}
	if score > 100 {
		return 100
	}
	return score
}

func companyAlias(name string) string {
	replacer := strings.NewReplacer("股份有限公司", "", "有限责任公司", "", "有限公司", "", "集团", "", "公司", "", "A", "", "Ｂ", "")
	return strings.TrimSpace(replacer.Replace(name))
}

func researchDedupKey(item ResearchItem) string {
	text := cleanEvidenceText(item.Title + " " + item.Summary)
	lower := strings.ToLower(text)
	year := firstPattern(lower, `20\d{2}`)
	period := normalizedReportPeriod(lower)
	if item.EventType == "业绩与财报" && isPerformanceForecastText(lower) {
		return fmt.Sprintf("%s-performance-forecast-%s-%s", item.AssetID, year, period)
	}
	if item.EventType == "增减持" && strings.Contains(lower, "减持") {
		role := "shareholder"
		if containsAnyTerm(lower, "控股股东", "实际控制人") {
			role = "controller"
		}
		return fmt.Sprintf("%s-share-reduction-%s", item.AssetID, role)
	}
	normalized := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, item.Title)
	if normalized == "" {
		normalized = item.ID
	}
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte(normalized))
	return fmt.Sprintf("%s-%x", item.AssetID, hasher.Sum64())
}

func isPerformanceForecastText(text string) bool {
	return containsAnyTerm(text, "业绩预告", "预计", "预增", "预减", "预亏", "预盈")
}

func normalizedReportPeriod(text string) string {
	aliases := []struct {
		period string
		terms  []string
	}{
		{"一季度", []string{"一季度", "第一季度", "一季报"}},
		{"半年度", []string{"半年度", "半年报", "上半年", "中报"}},
		{"三季度", []string{"三季度", "第三季度", "三季报", "前三季度"}},
		{"年度", []string{"年度", "年报", "全年"}},
	}
	for _, alias := range aliases {
		if containsAnyTerm(text, alias.terms...) {
			return alias.period
		}
	}
	return ""
}

func firstPattern(text, pattern string) string {
	match := regexp.MustCompile(pattern).FindString(text)
	return strings.TrimSpace(match)
}

func researchSourceLevel(item ResearchItem) string {
	source := strings.ToLower(item.Source)
	switch {
	case containsAnyTerm(source, "公司官网", "上交所", "深交所", "北交所", "sse", "szse", "bse"):
		return "official_announcement"
	case item.Type == "公告" || strings.Contains(source, "cninfo") || strings.Contains(source, "巨潮"):
		return "statutory_disclosure"
	case containsAnyTerm(source, "证券时报", "上海证券报", "中国证券报", "证券日报", "财联社", "eastmoney", "东方财富"):
		return "authoritative_financial_media"
	default:
		return "ordinary_news"
	}
}

func researchSourceRank(level string) int {
	return map[string]int{
		"official_announcement": 4, "statutory_disclosure": 3,
		"authoritative_financial_media": 2, "ordinary_news": 1,
	}[level]
}

func researchFactStatus(item ResearchItem) string {
	text := cleanEvidenceText(item.Title + " " + item.Summary)
	if item.EventType == "业绩与财报" && isPerformanceForecastText(text) {
		return "unaudited_forecast"
	}
	if item.Type == "公告" && item.BodyRead {
		return "confirmed_fact"
	}
	if item.Type == "公告" {
		return "unverified"
	}
	if item.SourceLevel == "authoritative_financial_media" {
		return "media_summary"
	}
	return "unverified"
}

func classifyResearchItemImpact(item ResearchItem) string {
	if item.Type == "公告" && !item.BodyRead {
		return "待核实"
	}
	text := strings.ToLower(cleanEvidenceText(item.Title + " " + item.Summary))
	if item.EventType == "业绩与财报" && isPerformanceForecastText(text) {
		if containsAnyTerm(text, "同比增长", "增长", "上升", "扭亏", "预增", "预盈") {
			return "偏正面"
		}
		if containsAnyTerm(text, "同比下降", "下降", "下滑", "亏损", "预减", "预亏") {
			return "偏负面"
		}
		return "待核实"
	}
	if item.EventType == "增减持" && strings.Contains(text, "减持") {
		return "偏负面"
	}
	return classifyResearchImpact(text)
}

func classifyResearchImpact(text string) string {
	text = strings.ToLower(cleanEvidenceText(text))
	if containsAnyTerm(text, "处罚", "立案", "减持", "亏损", "下滑", "违约", "退市", "诉讼", "终止", "风险提示") {
		return "偏负面"
	}
	if containsAnyTerm(text, "增持", "回购", "中标", "增长", "扭亏", "分红", "预增") {
		return "偏正面"
	}
	return "待核实"
}

func researchImpactDirection(impact string) string {
	switch impact {
	case "偏正面":
		return "positive"
	case "偏负面":
		return "negative"
	default:
		return "neutral"
	}
}

func containsAnyTerm(text string, terms ...string) bool {
	for _, term := range terms {
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}
