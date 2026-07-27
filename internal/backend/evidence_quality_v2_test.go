package backend

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestValidateCatalogAssetRejectsAbnormalCodes(t *testing.T) {
	tests := []struct {
		asset Asset
		valid bool
	}{
		{Asset{ID: "000001.SZ", Code: "000001", Name: "平安银行", Exchange: "SZ", Market: "A股"}, true},
		{Asset{ID: "600519.SH", Code: "600519", Name: "贵州茅台", Exchange: "SH", Market: "A股"}, true},
		{Asset{ID: "510300.SH", Code: "510300", Name: "沪深300ETF", Exchange: "SH", Market: "ETF"}, true},
		{Asset{ID: "751240.SZ", Code: "751240", Name: "异常证券", Exchange: "SZ", Market: "A股"}, false},
		{Asset{ID: "000001.SH", Code: "000001", Name: "错配证券", Exchange: "SH", Market: "A股"}, false},
		{Asset{ID: "600519.SZ", Code: "600519", Name: "错配证券", Exchange: "SZ", Market: "A股"}, false},
	}
	for _, test := range tests {
		err := validateCatalogAsset(test.asset)
		if (err == nil) != test.valid {
			t.Fatalf("asset %s valid=%v err=%v", test.asset.ID, test.valid, err)
		}
	}
}

func TestIndustryFundamentalProfilesDoNotScoreInapplicableMetrics(t *testing.T) {
	bank := selectFundamentalProfile("银行")
	if bank.Allowed["gross_margin"] || bank.Allowed["current_ratio"] || !bank.DebtNeutral {
		t.Fatalf("unexpected bank profile: %+v", bank)
	}
	growth := selectFundamentalProfile("半导体")
	if growth.PositiveGrowthAt != 10 || !growth.Allowed["gross_margin"] {
		t.Fatalf("unexpected growth profile: %+v", growth)
	}
}

func TestCurateMessageItemsFiltersAndDeduplicates(t *testing.T) {
	asset := Asset{ID: "300750.SZ", Code: "300750", Name: "宁德时代", Industry: "电池"}
	items := []ResearchItem{
		{ID: "announcement", AssetID: asset.ID, Type: "公告", Title: "关于回购股份的公告", PublishedAt: "2026-07-22T10:00:00+08:00", Source: "CNInfo"},
		{ID: "news-new", AssetID: asset.ID, Type: "新闻", Title: "宁德时代发布回购计划", PublishedAt: "2026-07-22T11:00:00+08:00", Source: "媒体A"},
		{ID: "news-old", AssetID: asset.ID, Type: "新闻", Title: "宁德时代：发布回购计划", PublishedAt: "2026-07-21T11:00:00+08:00", Source: "媒体B"},
		{ID: "irrelevant", AssetID: asset.ID, Type: "新闻", Title: "市场午后震荡", PublishedAt: "2026-07-22T12:00:00+08:00", Source: "媒体C"},
	}
	curated := curateMessageItems(asset, items)
	if len(curated) != 2 {
		t.Fatalf("expected announcement and one relevant news item, got %+v", curated)
	}
	for _, item := range curated {
		if item.Relevance < minimumNewsRelevance || item.DedupKey == "" || item.EventType == "" {
			t.Fatalf("message quality metadata missing: %+v", item)
		}
	}
}

func TestAopuOpticalRegressionMergesAnnouncementsAndNews(t *testing.T) {
	asset := Asset{ID: "002338.SZ", Code: "002338", Name: "奥普光电", Industry: "光学光电子"}
	items := []ResearchItem{
		{
			ID: "forecast-announcement", AssetID: asset.ID, Type: "公告", Source: "CNInfo", BodyRead: true,
			Title: "2026年半年度业绩预告", Summary: "归属于上市公司股东的净利润预计同比增长，预告数据未经审计。敬请投资者注意风险，行业景气可能下滑。",
			PublishedAt: "2026-07-14T18:00:00+08:00",
		},
		{
			ID: "forecast-news", AssetID: asset.ID, Type: "新闻", Source: "证券时报",
			Title: "奥普光电：预计2026年上半年净利同比增长90%-120%", Summary: "公司预计净利润同比增长。",
			PublishedAt: "2026-07-15T09:00:00+08:00",
		},
		{
			ID: "reduction-announcement", AssetID: asset.ID, Type: "公告", Source: "CNInfo", BodyRead: true,
			Title: "关于控股股东减持股份预披露公告", Summary: "控股股东计划减持不超过公司总股本1%的股份。",
			PublishedAt: "2026-07-16T18:00:00+08:00",
		},
		{
			ID: "reduction-news", AssetID: asset.ID, Type: "新闻", Source: "东方财富",
			Title: "奥普光电控股股东拟减持不超过1%股份", Summary: "公告称控股股东拟减持。",
			PublishedAt: "2026-07-17T09:00:00+08:00",
		},
	}
	curated := curateMessageItems(asset, items)
	if len(curated) != 2 {
		t.Fatalf("expected two merged events, got %+v", curated)
	}
	byType := map[string]ResearchItem{}
	for _, item := range curated {
		byType[item.EventType] = item
		if item.MergedSourceCount != 2 {
			t.Fatalf("each event must merge announcement and news once: %+v", item)
		}
		if item.SourceLevel != "statutory_disclosure" {
			t.Fatalf("statutory disclosure must outrank media summary: %+v", item)
		}
	}
	if forecast := byType["业绩与财报"]; forecast.Impact != "偏正面" || forecast.FactStatus != "unaudited_forecast" {
		t.Fatalf("forecast must be positive but unaudited: %+v", forecast)
	}
	if reduction := byType["增减持"]; reduction.Impact != "偏负面" {
		t.Fatalf("controlling-shareholder reduction must be one negative event: %+v", reduction)
	}
}

func TestReportPeriodAliasesMergeTheSameForecast(t *testing.T) {
	announcement := ResearchItem{AssetID: "002338.SZ", EventType: "业绩与财报", Title: "2026年半年度业绩预告"}
	media := ResearchItem{AssetID: "002338.SZ", EventType: "业绩与财报", Title: "预计2026年上半年净利同比增长90%-120%"}
	if researchDedupKey(announcement) != researchDedupKey(media) {
		t.Fatalf("period aliases must share a dedup key: %q != %q", researchDedupKey(announcement), researchDedupKey(media))
	}
}

func TestProviderTradingDayIsSeparateFromFetchTime(t *testing.T) {
	if got := tradingDayFromTencentTimestamp("20260724161415", "2026-07-26"); got != "2026-07-24" {
		t.Fatalf("Tencent trading day = %q", got)
	}
	if got := tradingDayFromTencentTimestamp("bad", "2026-07-26"); got != "2026-07-26" {
		t.Fatalf("invalid provider timestamp must preserve fallback, got %q", got)
	}
}

func TestAnnouncementBodyGateOnlyTargetsDirectionalEvents(t *testing.T) {
	if !announcementNeedsBody("关于控股股东减持股份预披露公告") || !announcementNeedsBody("2026年半年度业绩预告") {
		t.Fatal("directional announcements must read their bodies")
	}
	if announcementNeedsBody("关于召开股东大会的通知") {
		t.Fatal("routine announcement must not trigger a PDF download")
	}
}

func TestUnreadAnnouncementDoesNotReceiveDirection(t *testing.T) {
	asset := Asset{ID: "002338.SZ", Code: "002338", Name: "奥普光电"}
	items := curateMessageItems(asset, []ResearchItem{{
		ID: "announcement", AssetID: asset.ID, Type: "公告", Source: "CNInfo",
		Title: "2026年半年度业绩预告", Summary: "法定披露公告，尚未读取正文。",
	}})
	if len(items) != 1 || items[0].Impact != "待核实" || items[0].FactStatus != "unaudited_forecast" {
		t.Fatalf("title-only announcement must not be scored directionally: %+v", items)
	}
}

func TestAnalysisSnapshotPreservesMissingScoreAndUpsertsDailyVersion(t *testing.T) {
	app, err := New(Config{
		DBPath:          filepath.Join(t.TempDir(), "app.db"),
		MigrationsDir:   filepath.Join("..", "..", "migrations"),
		Python:          "python3",
		SidecarPath:     filepath.Join("..", "..", "analysis", "sidecar.py"),
		DisableDemoSeed: true,
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()
	_, err = app.db.Exec(`INSERT INTO assets(id, code, name, market, exchange, industry) VALUES('000001.SZ','000001','平安银行','A股','SZ','银行')`)
	if err != nil {
		t.Fatalf("insert asset: %v", err)
	}
	missingScore := json.RawMessage(`{"tradingDay":"2026-07-22","score":null,"coverage":{"percent":50},"trend":"数据不足","scoringVersion":"stock-analysis-evidence-v1","source":"structured_evidence"}`)
	if err := app.persistAnalysisSnapshot("000001.SZ", missingScore); err != nil {
		t.Fatalf("persist missing score: %v", err)
	}
	scored := json.RawMessage(`{"tradingDay":"2026-07-22","score":72,"coverage":{"percent":100},"trend":"强势","scoringVersion":"stock-analysis-evidence-v1","source":"structured_evidence"}`)
	if err := app.persistAnalysisSnapshot("000001.SZ", scored); err != nil {
		t.Fatalf("upsert score: %v", err)
	}
	snapshots, err := app.GetAnalysisSnapshots("000001.SZ", 10)
	if err != nil {
		t.Fatalf("get snapshots: %v", err)
	}
	if len(snapshots) != 1 || snapshots[0].Score == nil || *snapshots[0].Score != 72 || snapshots[0].CoveragePercent != 100 {
		t.Fatalf("unexpected snapshots: %+v", snapshots)
	}
}
