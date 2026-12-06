package service

import (
	"math"
	"testing"

	"peak/libs/domain"
)

// twrFor 用固定日期序列运行估值引擎，返回时间加权收益率。
func twrFor(t *testing.T, data portfolioData, dates []string) *float64 {
	t.Helper()
	return computePortfolio(data, nil, dates).twr
}

func flowIn(date string, cents int64) CashFlowView {
	return CashFlowView{FlowDate: date, Direction: domain.LedgerFlowIn, AmountCents: cents}
}

func flowOut(date string, cents int64) CashFlowView {
	return CashFlowView{FlowDate: date, Direction: domain.LedgerFlowOut, AmountCents: cents}
}

func dividend(date string, cents int64) CashAdjustmentView {
	return CashAdjustmentView{AdjustDate: date, Kind: domain.LedgerCashDividend, AmountCents: cents}
}

func assertTWR(t *testing.T, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("twr = nil, want %v", want)
	}
	if math.Abs(*got-want) > 1e-9 {
		t.Fatalf("twr = %v, want %v", *got, want)
	}
}

func TestTWRSinglePeriodWithoutFlows(t *testing.T) {
	data := portfolioData{
		opening: CashAccountView{OpeningDate: "2026-01-01", OpeningCents: 100_000},
		adjusts: []CashAdjustmentView{dividend("2026-01-02", 10_000)},
	}
	assertTWR(t, twrFor(t, data, []string{"2026-01-01", "2026-01-02"}), 0.1)
}

func TestTWRMidPeriodInflowDoesNotInflateReturn(t *testing.T) {
	// 期初 100 元，次日再投入 100 元并分红 10 元：当日收益仍为 10%，
	// 入金不能计入收益率。
	data := portfolioData{
		flows:   []CashFlowView{flowIn("2026-01-01", 100_000), flowIn("2026-01-02", 100_000)},
		adjusts: []CashAdjustmentView{dividend("2026-01-02", 10_000)},
	}
	assertTWR(t, twrFor(t, data, []string{"2026-01-01", "2026-01-02", "2026-01-03"}), 0.1)
}

func TestTWRMidPeriodOutflowDoesNotDeflateReturn(t *testing.T) {
	// 期初 100 元，次日转出 50 元并分红 10 元：当日收益 10%，
	// 转出同样不能计入收益率。
	data := portfolioData{
		flows:   []CashFlowView{flowIn("2026-01-01", 100_000), flowOut("2026-01-02", 50_000)},
		adjusts: []CashAdjustmentView{dividend("2026-01-02", 10_000)},
	}
	assertTWR(t, twrFor(t, data, []string{"2026-01-01", "2026-01-02", "2026-01-03"}), 0.1)
}

func TestTWRChainsMultipleSubPeriods(t *testing.T) {
	// 两段各 10% 的收益，中间一笔入金：TWR = 1.1 × 1.0 × 1.1 - 1 = 21%。
	data := portfolioData{
		flows: []CashFlowView{
			flowIn("2026-01-01", 100_000),
			flowIn("2026-01-03", 100_000),
		},
		adjusts: []CashAdjustmentView{
			dividend("2026-01-02", 10_000),
			dividend("2026-01-04", 21_000),
		},
	}
	assertTWR(t, twrFor(t, data, []string{"2026-01-01", "2026-01-02", "2026-01-03", "2026-01-04"}), 0.21)
}

func TestTWRMarksZeroValueSegmentWithoutBreakingChain(t *testing.T) {
	// 首日尚无资金，市值为 0：该段无法计算收益率，应跳过而不是让整条链失效。
	data := portfolioData{
		flows:   []CashFlowView{flowIn("2026-01-02", 100_000)},
		adjusts: []CashAdjustmentView{dividend("2026-01-03", 10_000)},
	}
	assertTWR(t, twrFor(t, data, []string{"2026-01-01", "2026-01-02", "2026-01-03"}), 0.1)
}

func TestTWRInternalTradeIsNeutral(t *testing.T) {
	// 买入只是现金换成持仓，不应作为现金流影响收益率；次日上涨 1% 才体现为收益。
	data := portfolioData{
		assets: []AssetView{{Symbol: "600519", Alias: "贵州茅台", Kind: domain.LedgerAssetStock}},
		trades: []TradeView{{
			Symbol: "600519", TradeDate: "2026-01-02", Direction: domain.LedgerTradeBuy,
			Status: domain.LedgerTradeConfirmed, SharesScaled: 1_000_000,
			PriceScaled: 1_000_000, AmountCents: 1_000_000,
		}},
		opening: CashAccountView{OpeningDate: "2026-01-01", OpeningCents: 10_000_000},
	}
	quotes := map[string][]quotePoint{
		"600519": {
			{date: "2026-01-02", price: 1_000_000},
			{date: "2026-01-03", price: 1_100_000},
		},
	}
	got := computePortfolio(data, quotes, []string{"2026-01-01", "2026-01-02", "2026-01-03"}).twr
	assertTWR(t, got, 0.01)
}
