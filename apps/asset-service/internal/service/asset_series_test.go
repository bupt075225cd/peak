package service

import (
	"math"
	"testing"

	"peak/libs/domain"
)

func findAssetSeries(t *testing.T, items []AssetReturnsSeries, symbol string) AssetReturnsSeries {
	t.Helper()
	for _, item := range items {
		if item.Symbol == symbol {
			return item
		}
	}
	t.Fatalf("asset series %q not found in %+v", symbol, items)
	return AssetReturnsSeries{}
}

func findPosition(t *testing.T, items []ReturnsPosition, symbol string) ReturnsPosition {
	t.Helper()
	for _, item := range items {
		if item.Symbol == symbol {
			return item
		}
	}
	t.Fatalf("position %q not found in %+v", symbol, items)
	return ReturnsPosition{}
}

func dividendFor(symbol, date string, cents int64) CashAdjustmentView {
	return CashAdjustmentView{
		Symbol: symbol, AdjustDate: date,
		Kind: domain.LedgerCashDividend, AmountCents: cents,
	}
}

func TestComputePortfolioAssetSeries(t *testing.T) {
	data := portfolioData{
		assets: []AssetView{
			{Symbol: "600519", Alias: "贵州茅台", Kind: domain.LedgerAssetStock},
			{Symbol: "000001", Alias: "平安银行", Kind: domain.LedgerAssetStock},
			{Symbol: "300750", Alias: "宁德时代", Kind: domain.LedgerAssetStock},
		},
		trades: []TradeView{
			{
				Symbol: "600519", TradeDate: "2026-01-02", Direction: domain.LedgerTradeBuy,
				Status: domain.LedgerTradeConfirmed, SharesScaled: 1_000_000,
				PriceScaled: 100_000, AmountCents: 100_000, FeeCents: 100,
			},
			{
				Symbol: "000001", TradeDate: "2026-01-03", Direction: domain.LedgerTradeBuy,
				Status: domain.LedgerTradeConfirmed, SharesScaled: 500_000,
				PriceScaled: 200_000, AmountCents: 100_000,
			},
			{
				Symbol: "600519", TradeDate: "2026-01-04", Direction: domain.LedgerTradeSell,
				Status: domain.LedgerTradeConfirmed, SharesScaled: 400_000,
				PriceScaled: 120_000, AmountCents: 48_000, FeeCents: 50,
			},
		},
		adjusts: []CashAdjustmentView{dividendFor("600519", "2026-01-05", 5_000)},
		opening: CashAccountView{OpeningDate: "2026-01-01", OpeningCents: 1_000_000},
	}
	quotes := map[string][]quotePoint{
		"600519": {
			{date: "2026-01-02", price: 100_000},
			{date: "2026-01-03", price: 110_000},
			{date: "2026-01-04", price: 120_000},
			{date: "2026-01-05", price: 130_000},
			{date: "2026-01-06", price: 140_000},
		},
		"000001": {
			{date: "2026-01-03", price: 200_000},
			{date: "2026-01-04", price: 210_000},
			{date: "2026-01-05", price: 220_000},
			{date: "2026-01-06", price: 230_000},
		},
	}
	result := computePortfolio(data, quotes, []string{
		"2026-01-01", "2026-01-02", "2026-01-03", "2026-01-04", "2026-01-05", "2026-01-06",
	})

	if len(result.assetSeries) != 2 {
		t.Fatalf("asset series count = %d, want 2: %+v", len(result.assetSeries), result.assetSeries)
	}
	moutai := findAssetSeries(t, result.assetSeries, "600519")
	if moutai.Name != "贵州茅台" || moutai.Kind != domain.LedgerAssetStock {
		t.Fatalf("moutai meta = %+v", moutai)
	}
	wantDates := []string{"2026-01-02", "2026-01-03", "2026-01-04", "2026-01-05", "2026-01-06"}
	wantPnL := []int64{-100, 9_900, 19_850, 30_850, 36_850}
	if len(moutai.Series) != len(wantDates) {
		t.Fatalf("moutai series = %+v", moutai.Series)
	}
	for i, point := range moutai.Series {
		if point.Date != wantDates[i] || point.CumulativeReturnCents != wantPnL[i] {
			t.Fatalf("moutai point[%d] = %+v, want %s/%d", i, point, wantDates[i], wantPnL[i])
		}
	}
	if moutai.CumulativeReturnCents != 36_850 {
		t.Fatalf("moutai cumulative = %d", moutai.CumulativeReturnCents)
	}
	// 资产级指标：期末市值、区间天数、TWR/MWR/年化。
	if moutai.ValueCents != 84_000 || moutai.Days != 5 {
		t.Fatalf("moutai summary = %+v", moutai)
	}
	if moutai.TWR == nil || math.Abs(*moutai.TWR-0.48912286324786325) > 1e-9 {
		t.Fatalf("moutai twr = %v", moutai.TWR)
	}
	if moutai.MWR == nil || moutai.Annualized == nil {
		t.Fatalf("moutai mwr = %v annualized = %v", moutai.MWR, moutai.Annualized)
	}

	// 已实现收益 + 未实现收益 + 分红应等于资产曲线终值。
	position := findPosition(t, result.positions, "600519")
	if position.SharesScaled != 600_000 || position.PnLCents != 23_940 {
		t.Fatalf("moutai position = %+v", position)
	}
	if position.PnLCents+7_910+5_000 != moutai.CumulativeReturnCents {
		t.Fatalf("moutai pnl mismatch: position=%d series=%d", position.PnLCents, moutai.CumulativeReturnCents)
	}

	pingan := findAssetSeries(t, result.assetSeries, "000001")
	if len(pingan.Series) != 4 || pingan.Series[0].Date != "2026-01-03" || pingan.CumulativeReturnCents != 15_000 {
		t.Fatalf("pingan series = %+v", pingan)
	}
	if pingan.Series[0].CumulativeReturnCents != 0 || pingan.Series[3].CumulativeReturnCents != 15_000 {
		t.Fatalf("pingan pnl = %+v", pingan.Series)
	}

	// 没有交易的资产不产生可选曲线。
	for _, item := range result.assetSeries {
		if item.Symbol == "300750" {
			t.Fatalf("asset without trades should not have a series: %+v", item)
		}
	}
}

func TestComputePortfolioAssetSeriesTrimsClosedPosition(t *testing.T) {
	data := portfolioData{
		assets: []AssetView{{Symbol: "601398", Alias: "工商银行", Kind: domain.LedgerAssetStock}},
		trades: []TradeView{
			{
				Symbol: "601398", TradeDate: "2026-01-02", Direction: domain.LedgerTradeBuy,
				Status: domain.LedgerTradeConfirmed, SharesScaled: 100_000,
				PriceScaled: 50_000, AmountCents: 50_000,
			},
			{
				Symbol: "601398", TradeDate: "2026-01-04", Direction: domain.LedgerTradeSell,
				Status: domain.LedgerTradeConfirmed, SharesScaled: 100_000,
				PriceScaled: 60_000, AmountCents: 60_000,
			},
		},
		opening: CashAccountView{OpeningDate: "2026-01-01", OpeningCents: 1_000_000},
	}
	quotes := map[string][]quotePoint{
		"601398": {
			{date: "2026-01-02", price: 50_000},
			{date: "2026-01-03", price: 55_000},
			{date: "2026-01-04", price: 60_000},
			{date: "2026-01-05", price: 65_000},
			{date: "2026-01-06", price: 70_000},
		},
	}
	result := computePortfolio(data, quotes, []string{
		"2026-01-01", "2026-01-02", "2026-01-03", "2026-01-04", "2026-01-05", "2026-01-06",
	})

	series := findAssetSeries(t, result.assetSeries, "601398")
	if len(series.Series) != 3 {
		t.Fatalf("closed series should end at the sell date: %+v", series.Series)
	}
	if series.Series[2].Date != "2026-01-04" || series.Series[2].CumulativeReturnCents != 10_000 {
		t.Fatalf("closed series last point = %+v", series.Series[2])
	}
}

func TestComputePortfolioAssetSeriesUnknownSymbol(t *testing.T) {
	data := portfolioData{
		trades: []TradeView{{
			Symbol: "999999", TradeDate: "2026-01-02", Direction: domain.LedgerTradeBuy,
			Status: domain.LedgerTradeConfirmed, SharesScaled: 100_000,
			PriceScaled: 100_000, AmountCents: 10_000,
		}},
		adjusts: []CashAdjustmentView{dividendFor("999999", "2026-01-01", 1_000)},
		opening: CashAccountView{OpeningDate: "2026-01-01", OpeningCents: 100_000},
	}
	quotes := map[string][]quotePoint{
		"999999": {
			{date: "2026-01-02", price: 100_000},
			{date: "2026-01-03", price: 110_000},
		},
	}
	result := computePortfolio(data, quotes, []string{"2026-01-01", "2026-01-02", "2026-01-03"})

	if len(result.assetSeries) != 1 {
		t.Fatalf("asset series = %+v", result.assetSeries)
	}
	series := result.assetSeries[0]
	if series.Symbol != "999999" || series.Name != "999999" || series.Kind != "" {
		t.Fatalf("unknown symbol meta = %+v", series)
	}
	if len(series.Series) != 2 || series.Series[0].Date != "2026-01-02" {
		t.Fatalf("unknown symbol series = %+v", series.Series)
	}
	if series.Series[0].CumulativeReturnCents != 1_000 || series.CumulativeReturnCents != 2_000 {
		t.Fatalf("unknown symbol pnl = %+v", series.Series)
	}
}

func TestTrimAssetSeriesDownsamples(t *testing.T) {
	points := []ReturnsPoint{
		{Date: "2026-01-01", CumulativeReturnCents: 1},
		{Date: "2026-01-02", CumulativeReturnCents: 2},
		{Date: "2026-01-03", CumulativeReturnCents: 3},
		{Date: "2026-01-04", CumulativeReturnCents: 4},
		{Date: "2026-01-05", CumulativeReturnCents: 5},
	}
	got := trimAssetSeries([]AssetReturnsSeries{{Symbol: "A", Series: points}}, "2026-01-01", 3)
	if len(got) != 1 || len(got[0].Series) != 3 {
		t.Fatalf("downsampled series = %+v", got)
	}
	if got[0].Series[len(got[0].Series)-1].Date != "2026-01-05" || got[0].CumulativeReturnCents != 5 {
		t.Fatalf("downsampled tail = %+v", got[0])
	}
}

func TestTrimAssetSeries(t *testing.T) {
	items := []AssetReturnsSeries{
		{
			Symbol:                "A",
			CumulativeReturnCents: 999,
			Series: []ReturnsPoint{
				{Date: "2026-01-01", CumulativeReturnCents: 1},
				{Date: "2026-01-02", CumulativeReturnCents: 2},
				{Date: "2026-01-03", CumulativeReturnCents: 3},
			},
		},
		{
			Symbol: "B",
			Series: []ReturnsPoint{{Date: "2026-01-01", CumulativeReturnCents: 1}},
		},
	}
	got := trimAssetSeries(items, "2026-01-02", 10)
	if len(got) != 1 || got[0].Symbol != "A" {
		t.Fatalf("trimmed items = %+v", got)
	}
	if len(got[0].Series) != 2 || got[0].Series[0].Date != "2026-01-02" {
		t.Fatalf("trimmed series = %+v", got[0].Series)
	}
	if got[0].CumulativeReturnCents != 3 {
		t.Fatalf("trimmed cumulative = %d, want 3", got[0].CumulativeReturnCents)
	}
	if empty := trimAssetSeries(nil, "2026-01-01", 10); len(empty) != 0 {
		t.Fatalf("empty input = %+v", empty)
	}
}
