package backend

import "testing"

func TestMergeLiveQuoteIntoDailyKLine(t *testing.T) {
	rows := []KLine{{AssetID: "300750.SZ", Date: "2026-07-10", Open: 370, High: 380, Low: 365, Close: 375, Volume: 100}}
	merged := mergeLiveQuoteIntoDailyKLine(rows, Quote{
		AssetID: "300750.SZ", TradingDay: "2026-07-10", Open: 372, High: 384, Low: 368, Price: 381,
		Amount: 12.5, Source: "eastmoney", FetchedAt: "2026-07-10T10:00:00+08:00",
	})
	if len(merged) != 1 {
		t.Fatalf("expected current-day candle replacement, got %d rows", len(merged))
	}
	last := merged[0]
	if last.Open != 372 || last.High != 384 || last.Low != 368 || last.Close != 381 || last.Source != "eastmoney+live-daily" {
		t.Fatalf("unexpected live candle: %+v", last)
	}
}
