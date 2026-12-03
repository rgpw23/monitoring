package analytics

import (
	"math"
	"testing"
	"time"

	"cs2economy/internal/domain"
)

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestCPIIndex(t *testing.T) {
	lines := []BasketLine{
		{ItemID: 1, Weight: 0.5, SteamCents: 11000},
		{ItemID: 2, Weight: 0.3, SteamCents: 22000},
		{ItemID: 3, Weight: 0.2, SteamCents: 5000},
	}
	baselines := map[int64]int64{1: 10000, 2: 20000, 3: 5000}

	index, count := CPIIndex(lines, baselines)
	if count != 3 {
		t.Fatalf("count = %d, want 3", count)
	}
	// 0.5*1.1 + 0.3*1.1 + 0.2*1.0 = 1.08 → 108
	if !almostEqual(index, 108) {
		t.Fatalf("index = %v, want 108", index)
	}
}

func TestCPIIndexSkipsItemsWithoutBaseline(t *testing.T) {
	lines := []BasketLine{
		{ItemID: 1, Weight: 0.5, SteamCents: 11000},
		{ItemID: 2, Weight: 0.5, SteamCents: 22000},
	}
	baselines := map[int64]int64{1: 10000}

	index, count := CPIIndex(lines, baselines)
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
	if !almostEqual(index, 110) {
		t.Fatalf("index = %v, want 110", index)
	}
}

func TestSteamRate(t *testing.T) {
	lines := []BasketLine{
		{ItemID: 1, Weight: 0.5, SteamCents: 12000, CSFloatCents: 10000},
		{ItemID: 2, Weight: 0.5, SteamCents: 24000, CSFloatCents: 20000},
	}
	rate, ok := SteamRate(lines)
	if !ok {
		t.Fatal("rate should be available")
	}
	if !almostEqual(rate, 1.2) {
		t.Fatalf("rate = %v, want 1.2", rate)
	}
}

func TestSteamRateWithoutCashData(t *testing.T) {
	lines := []BasketLine{{ItemID: 1, Weight: 1, SteamCents: 12000}}
	if _, ok := SteamRate(lines); ok {
		t.Fatal("rate must be unavailable without CSFloat prices")
	}
}

func TestDerivedMetrics(t *testing.T) {
	if got := InflationPct(110, 100); !almostEqual(got, 10) {
		t.Fatalf("inflation = %v, want 10", got)
	}
	if got := InflationPct(100, 0); got != 0 {
		t.Fatalf("inflation with zero base = %v, want 0", got)
	}
	if got := AccessibilityIndex(0.75, domain.KeyPriceUSD); !almostEqual(got, 0.75/2.49) {
		t.Fatalf("accessibility = %v", got)
	}
	spread, ok := SpreadPct(12000, 10000)
	if !ok || !almostEqual(spread, 20) {
		t.Fatalf("spread = %v, ok = %v", spread, ok)
	}
}

func TestBuildHistoryRows(t *testing.T) {
	now := testTime()
	snapshots := []domain.PriceSnapshot{
		{CapturedAt: now, Source: domain.SourceSteam, PriceCents: 1200},
		{CapturedAt: now, Source: domain.SourceCSFloat, PriceCents: 1000},
	}
	rows := BuildHistoryRows(snapshots)
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if rows[0].Spread == nil || !almostEqual(*rows[0].Spread, 20) {
		t.Fatalf("spread = %v, want 20", rows[0].Spread)
	}
}

func TestTopMovers(t *testing.T) {
	now := testTime()
	makeQuote := func(id int64, current, previous int64) domain.ItemQuote {
		return domain.ItemQuote{
			Item:      domain.Item{ID: id, DisplayName: "item"},
			Steam:     &domain.PriceSnapshot{ItemID: id, PriceCents: current},
			SteamPrev: &domain.PriceSnapshot{ItemID: id, PriceCents: previous, CapturedAt: now},
			CSFloat:   &domain.PriceSnapshot{ItemID: id, PriceCents: current},
		}
	}
	quotes := []domain.ItemQuote{
		makeQuote(1, 110, 100),
		makeQuote(2, 90, 100),
		makeQuote(3, 100, 100),
	}
	gainers, losers := topMovers(quotes, 5)
	if len(gainers) != 1 || gainers[0].Item.ID != 1 {
		t.Fatalf("gainers = %+v", gainers)
	}
	if len(losers) != 1 || losers[0].Item.ID != 2 {
		t.Fatalf("losers = %+v", losers)
	}
}

func testTime() time.Time {
	return time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
}
