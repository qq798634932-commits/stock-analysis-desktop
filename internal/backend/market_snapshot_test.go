package backend

import (
	"testing"
	"time"
)

func TestEastMoneyTradingDayUsesProviderTimestamp(t *testing.T) {
	location := time.FixedZone("Asia/Shanghai", 8*60*60)
	now := time.Date(2026, 7, 18, 12, 0, 0, 0, location)
	lastTrade := time.Date(2026, 7, 17, 15, 0, 0, 0, location)
	rows := []map[string]any{{"f124": float64(lastTrade.Unix())}}

	if got := eastMoneyTradingDay(rows, now); got != "2026-07-17" {
		t.Fatalf("expected provider trading day, got %s", got)
	}
}

func TestEastMoneyTradingDayFallsBackToPreviousWeekday(t *testing.T) {
	location := time.FixedZone("Asia/Shanghai", 8*60*60)
	saturday := time.Date(2026, 7, 18, 12, 0, 0, 0, location)

	if got := eastMoneyTradingDay(nil, saturday); got != "2026-07-17" {
		t.Fatalf("expected previous weekday, got %s", got)
	}
}
