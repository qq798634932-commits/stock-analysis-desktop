package backend

import "testing"

func TestEastMoneySearchAssetSeparatesListedAndOTCFunds(t *testing.T) {
	listed, ok := eastMoneySearchAsset("161725", "白酒基金LOF", "10", "0", "基金", "0.161725")
	if !ok {
		t.Fatal("listed fund should be accepted")
	}
	if listed.ID != "161725.SZ" || listed.Market != "ETF" {
		t.Fatalf("unexpected listed fund classification: %+v", listed)
	}

	otc, ok := eastMoneySearchAsset("161725", "招商中证白酒指数(LOF)A", "OTCFUND", "150", "基金", "150.161725")
	if !ok {
		t.Fatal("OTC fund should be accepted")
	}
	if otc.ID != "161725.FUND" || otc.Market != "基金" || otc.Exchange != "FUND" {
		t.Fatalf("unexpected OTC fund classification: %+v", otc)
	}
}

func TestParseEastMoneyFundEstimate(t *testing.T) {
	raw := []byte(`jsonpgz({"fundcode":"161725","name":"招商中证白酒指数(LOF)A","jzrq":"2026-07-15","dwjz":"0.5370","gsz":"0.5401","gszzl":"0.58","gztime":"2026-07-16 15:00"});`)
	estimate, err := parseEastMoneyFundEstimate(raw)
	if err != nil {
		t.Fatal(err)
	}
	if estimate.FundCode != "161725" || estimate.Estimate != "0.5401" || estimate.Change != "0.58" {
		t.Fatalf("unexpected estimate: %+v", estimate)
	}
}

func TestAggregateFundKLines(t *testing.T) {
	rows := []KLine{
		{AssetID: "161725.FUND", Date: "2026-07-13", Open: 0.50, High: 0.51, Low: 0.49, Close: 0.50},
		{AssetID: "161725.FUND", Date: "2026-07-14", Open: 0.50, High: 0.53, Low: 0.50, Close: 0.52},
		{AssetID: "161725.FUND", Date: "2026-07-20", Open: 0.52, High: 0.54, Low: 0.51, Close: 0.53},
	}
	weekly := aggregateFundKLines(rows, "周线")
	if len(weekly) != 2 {
		t.Fatalf("expected two weekly rows, got %d", len(weekly))
	}
	if weekly[0].Open != 0.50 || weekly[0].Close != 0.52 || weekly[0].High != 0.53 || weekly[0].Low != 0.49 {
		t.Fatalf("unexpected first weekly row: %+v", weekly[0])
	}
}

func TestNormalizeImportMarketKeepsOTCFundDistinct(t *testing.T) {
	market, exchange := normalizeImportMarket("基金", "", "161725")
	if market != "基金" || exchange != "FUND" {
		t.Fatalf("unexpected fund import normalization: %s %s", market, exchange)
	}
	if id := importAssetID("161725", market, exchange); id != "161725.FUND" {
		t.Fatalf("unexpected fund asset id: %s", id)
	}
}
