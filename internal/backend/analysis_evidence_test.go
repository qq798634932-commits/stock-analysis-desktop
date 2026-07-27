package backend

import (
	"path/filepath"
	"testing"
)

func TestCoverageRequiresThreeOfFourDimensions(t *testing.T) {
	dimensions := []DimensionAnalysis{
		{Name: "技术面", Status: EvidenceAvailable},
		{Name: "基本面", Status: EvidenceAvailable},
		{Name: "资金面", Status: EvidenceFailed},
		{Name: "消息面", Status: EvidenceUnavailable},
	}
	coverage := coverageForDimensions(dimensions, 4)
	if coverage.Percent != 50 || coverage.ScoreAllowed {
		t.Fatalf("expected 50%% coverage with scoring disabled, got %+v", coverage)
	}

	dimensions[3].Status = EvidenceConfirmedEmpty
	coverage = coverageForDimensions(dimensions, 4)
	if coverage.Percent != 75 || !coverage.ScoreAllowed {
		t.Fatalf("expected 75%% coverage with scoring enabled, got %+v", coverage)
	}
}

func TestStaleEvidenceDoesNotCountAsCoverage(t *testing.T) {
	dimensions := []DimensionAnalysis{
		{Name: "技术面", Status: EvidenceAvailable},
		{Name: "基本面", Status: EvidenceStale},
		{Name: "资金面", Status: EvidenceAvailable},
		{Name: "消息面", Status: EvidenceStale},
	}
	coverage := coverageForDimensions(dimensions, 4)
	if coverage.CoveredDimensions != 2 || coverage.ScoreAllowed {
		t.Fatalf("stale evidence must not enable scoring: %+v", coverage)
	}
}

func TestConfirmedEmptyDiffersFromFetchFailure(t *testing.T) {
	confirmed := DimensionAnalysis{Name: "消息面", Status: EvidenceConfirmedEmpty, Conclusion: "确认无事件"}
	failed := failedDimension("消息面", errFixture("network unavailable"))
	if confirmed.Status == failed.Status {
		t.Fatalf("confirmed empty and failed must remain distinct: confirmed=%+v failed=%+v", confirmed, failed)
	}
	if failed.Error == "" {
		t.Fatalf("failed dimension must retain the provider error")
	}
}

type errFixture string

func (err errFixture) Error() string { return string(err) }

func TestBuildAKShareMoneyFlowEvidence(t *testing.T) {
	rows := []map[string]any{
		{"日期": "2026-07-14", "主力净流入-净额": 100000000.0},
		{"日期": "2026-07-15", "主力净流入-净额": "200,000,000"},
		{"日期": "2026-07-16", "主力净流入-净额": -50000000.0},
		{"日期": "2026-07-17", "主力净流入-净额": 300000000.0},
		{"日期": "2026-07-18", "主力净流入-净额": 50000000.0, "主力净流入-净占比": "3.25%", "超大单净流入-净额": 20000000.0, "大单净流入-净额": 30000000.0},
	}
	result, err := buildAKShareMoneyFlowEvidence(rows, "http://127.0.0.1:8080/api/public/stock_individual_fund_flow")
	if err != nil {
		t.Fatalf("build AKShare evidence: %v", err)
	}
	if result.Dimension.Status != EvidenceAvailable || result.Dimension.DataTime != "2026-07-18" {
		t.Fatalf("unexpected AKShare dimension: %+v", result.Dimension)
	}
	if len(result.Dimension.Sources) != 1 || result.Dimension.Sources[0] != "AKShare/AKTools 资金流" {
		t.Fatalf("actual fallback source must be retained: %+v", result.Dimension.Sources)
	}
	if len(result.Dimension.Evidence) != 5 || result.Dimension.Evidence[1].Value != "3.25" {
		t.Fatalf("unexpected AKShare evidence: %+v", result.Dimension.Evidence)
	}
}

func TestAKShareMoneyFlowRejectsMissingRequiredFields(t *testing.T) {
	_, err := buildAKShareMoneyFlowEvidence([]map[string]any{{"日期": "2026-07-18", "主力净流入-净额": "-"}}, "http://127.0.0.1:8080")
	if err == nil {
		t.Fatalf("missing flow amount or ratio must not become zero-valued evidence")
	}
}

func TestEvidenceNumericDistinguishesMissingFromZero(t *testing.T) {
	if _, ok := evidenceNumeric(nil); ok {
		t.Fatalf("nil must not become a zero-valued fact")
	}
	if _, ok := evidenceNumeric("-"); ok {
		t.Fatalf("provider placeholder must not become a zero-valued fact")
	}
	value, ok := evidenceNumeric(0.0)
	if !ok || value != 0 {
		t.Fatalf("an explicit numeric zero remains valid evidence: value=%v ok=%v", value, ok)
	}
}

func TestMoneyEvidenceWithoutTradingDayCannotContributeScore(t *testing.T) {
	dimension := finalizeDimensionEvidence(DimensionAnalysis{
		Name: "资金面", Status: EvidenceAvailable, DataTime: "",
		Evidence: []EvidenceItem{{
			ID: "main_ratio", Dimension: "资金面", Label: "主力净流入占比",
			RawValue: 3.2, Value: "3.2", Unit: "%", Direction: "positive", Source: "fixture",
		}},
	})
	if dimension.QualityStatus != "missing_time" {
		t.Fatalf("missing trading day must invalidate money-flow quality: %+v", dimension)
	}
	if dimension.Evidence[0].ScoreContribution != nil {
		t.Fatalf("missing-time evidence must not contribute score: %+v", dimension.Evidence[0])
	}
	coverage := coverageForDimensions([]DimensionAnalysis{
		{Name: "技术面", Status: EvidenceAvailable, QualityStatus: "valid"},
		{Name: "基本面", Status: EvidenceAvailable, QualityStatus: "valid"},
		dimension,
		{Name: "消息面", Status: EvidenceUnavailable},
	}, 4)
	if coverage.Percent != 50 || coverage.ScoreAllowed {
		t.Fatalf("invalid money time must not count toward scoring coverage: %+v", coverage)
	}
}

func TestScoredEvidenceCarriesRecalculationFields(t *testing.T) {
	dimension := finalizeDimensionEvidence(DimensionAnalysis{
		Name: "基本面", Status: EvidenceAvailable, DataTime: "2026-06-30",
		Evidence: []EvidenceItem{{
			ID: "revenue_yoy", Dimension: "基本面", Label: "营收同比", RawValue: 12.5,
			Value: "12.5", Unit: "%", Direction: "positive", Source: "fixture",
			SourceURL: "https://example.test/report", DataTime: "2026-06-30",
		}},
	})
	item := dimension.Evidence[0]
	if item.RawValue == nil || item.Unit != "%" || item.ReportPeriod != "2026-06-30" ||
		item.SourceURL == "" || item.JudgmentRule == "" || item.QualityStatus != "valid" ||
		item.ScoreContribution == nil || *item.ScoreContribution != 2 {
		t.Fatalf("scored evidence is not independently auditable: %+v", item)
	}
}

func TestTrackedEvidenceAssetsOnlyIncludesWatchlistAndPositions(t *testing.T) {
	app, err := New(Config{
		DBPath: filepath.Join(t.TempDir(), "app.db"), MigrationsDir: filepath.Join("..", "..", "migrations"),
		Python: "python3", SidecarPath: filepath.Join("..", "..", "analysis", "sidecar.py"), DisableDemoSeed: true,
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()
	for _, asset := range []Asset{
		{ID: "000001.SZ", Code: "000001", Name: "平安银行", Market: "A股", Exchange: "SZ"},
		{ID: "600000.SH", Code: "600000", Name: "浦发银行", Market: "A股", Exchange: "SH"},
		{ID: "000002.SZ", Code: "000002", Name: "万科A", Market: "A股", Exchange: "SZ"},
		{ID: "00700.HK", Code: "00700", Name: "腾讯控股", Market: "港股", Exchange: "HK"},
	} {
		if _, err := app.db.Exec(`INSERT INTO assets(id, code, name, market, exchange) VALUES(?,?,?,?,?)`, asset.ID, asset.Code, asset.Name, asset.Market, asset.Exchange); err != nil {
			t.Fatalf("insert asset: %v", err)
		}
	}
	if _, err := app.db.Exec(`INSERT INTO watchlist_items(asset_id, group_id) VALUES('000001.SZ','focus'),('00700.HK','focus')`); err != nil {
		t.Fatalf("insert watchlist: %v", err)
	}
	if _, err := app.db.Exec(`INSERT INTO positions(asset_id, quantity, cost) VALUES('600000.SH',100,10)`); err != nil {
		t.Fatalf("insert position: %v", err)
	}
	assets, err := app.trackedEvidenceAssets()
	if err != nil {
		t.Fatalf("tracked evidence assets: %v", err)
	}
	if len(assets) != 2 || assets[0].ID != "600000.SH" || assets[1].ID != "000001.SZ" {
		t.Fatalf("expected only tracked A-share assets, got %+v", assets)
	}
}
