package service

import (
	"testing"

	"peak/libs/domain"
)

func memberIDPtr(id uint64) *uint64 { return &id }

func findMemberPosition(t *testing.T, items []ReturnsPosition, memberID *uint64) ReturnsPosition {
	t.Helper()
	for _, item := range items {
		if item.MemberID == nil && memberID == nil {
			return item
		}
		if item.MemberID != nil && memberID != nil && *item.MemberID == *memberID {
			return item
		}
	}
	t.Fatalf("position for member %v not found in %+v", memberID, items)
	return ReturnsPosition{}
}

// 同一标的由多位成员持有时，持仓明细按成员拆行，份额与成本可加总回聚合持仓。
func TestComputePortfolioPositionsSplitByMember(t *testing.T) {
	zhang, li := uint64(1), uint64(2)
	data := portfolioData{
		assets: []AssetView{{Symbol: "600519", Alias: "贵州茅台", Kind: domain.LedgerAssetStock}},
		trades: []TradeView{
			{
				Symbol: "600519", TradeDate: "2026-01-02", Direction: domain.LedgerTradeBuy,
				Status: domain.LedgerTradeConfirmed, SharesScaled: 1_000_000,
				PriceScaled: 100_000, AmountCents: 100_000,
				MemberID: memberIDPtr(zhang), MemberName: "张三",
			},
			{
				Symbol: "600519", TradeDate: "2026-01-03", Direction: domain.LedgerTradeBuy,
				Status: domain.LedgerTradeConfirmed, SharesScaled: 500_000,
				PriceScaled: 100_000, AmountCents: 50_000,
				MemberID: memberIDPtr(li), MemberName: "李四",
			},
		},
		opening: CashAccountView{OpeningDate: "2026-01-01", OpeningCents: 1_000_000},
	}
	quotes := map[string][]quotePoint{
		"600519": {{date: "2026-01-02", price: 100_000}},
	}
	result := computePortfolio(data, quotes, []string{"2026-01-01", "2026-01-02", "2026-01-03"})

	if len(result.positions) != 2 {
		t.Fatalf("positions = %+v", result.positions)
	}
	first := findMemberPosition(t, result.positions, &zhang)
	if first.MemberName != "张三" || first.SharesScaled != 1_000_000 || first.CostCents != 100_000 {
		t.Fatalf("zhang position = %+v", first)
	}
	second := findMemberPosition(t, result.positions, &li)
	if second.MemberName != "李四" || second.SharesScaled != 500_000 || second.CostCents != 50_000 {
		t.Fatalf("li position = %+v", second)
	}
	totalShares := first.SharesScaled + second.SharesScaled
	totalValue := first.ValueCents + second.ValueCents
	if totalShares != 1_500_000 || totalValue != sharesValueCents(1_500_000, 100_000) {
		t.Fatalf("split totals = %d/%d", totalShares, totalValue)
	}
	if first.PnLCents+second.PnLCents != totalValue-150_000 {
		t.Fatalf("split pnl = %d+%d", first.PnLCents, second.PnLCents)
	}
}

// 卖出优先扣减卖出成员自己的份额，其他成员的份额保持不变。
func TestComputePortfolioPositionsMemberSell(t *testing.T) {
	zhang, li := uint64(1), uint64(2)
	data := portfolioData{
		assets: []AssetView{{Symbol: "600519", Alias: "贵州茅台", Kind: domain.LedgerAssetStock}},
		trades: []TradeView{
			{
				Symbol: "600519", TradeDate: "2026-01-02", Direction: domain.LedgerTradeBuy,
				Status: domain.LedgerTradeConfirmed, SharesScaled: 1_000_000,
				PriceScaled: 100_000, AmountCents: 100_000,
				MemberID: memberIDPtr(zhang), MemberName: "张三",
			},
			{
				Symbol: "600519", TradeDate: "2026-01-02", Direction: domain.LedgerTradeBuy,
				Status: domain.LedgerTradeConfirmed, SharesScaled: 500_000,
				PriceScaled: 100_000, AmountCents: 50_000,
				MemberID: memberIDPtr(li), MemberName: "李四",
			},
			{
				Symbol: "600519", TradeDate: "2026-01-03", Direction: domain.LedgerTradeSell,
				Status: domain.LedgerTradeConfirmed, SharesScaled: 400_000,
				PriceScaled: 100_000, AmountCents: 40_000,
				MemberID: memberIDPtr(zhang), MemberName: "张三",
			},
		},
		opening: CashAccountView{OpeningDate: "2026-01-01", OpeningCents: 1_000_000},
	}
	quotes := map[string][]quotePoint{
		"600519": {{date: "2026-01-02", price: 100_000}},
	}
	result := computePortfolio(data, quotes, []string{"2026-01-01", "2026-01-02", "2026-01-03"})

	if len(result.positions) != 2 {
		t.Fatalf("positions = %+v", result.positions)
	}
	first := findMemberPosition(t, result.positions, &zhang)
	if first.SharesScaled != 600_000 {
		t.Fatalf("zhang shares = %d", first.SharesScaled)
	}
	second := findMemberPosition(t, result.positions, &li)
	if second.SharesScaled != 500_000 {
		t.Fatalf("li shares = %d", second.SharesScaled)
	}
	if first.CostCents+second.CostCents != 110_000 {
		t.Fatalf("cost split = %d+%d", first.CostCents, second.CostCents)
	}
}

// 没有成员归属的买入保持单行，MemberID 为空，与旧行为一致。
func TestComputePortfolioPositionsUnownedMember(t *testing.T) {
	data := portfolioData{
		assets: []AssetView{{Symbol: "600519", Alias: "贵州茅台", Kind: domain.LedgerAssetStock}},
		trades: []TradeView{{
			Symbol: "600519", TradeDate: "2026-01-02", Direction: domain.LedgerTradeBuy,
			Status: domain.LedgerTradeConfirmed, SharesScaled: 1_000_000,
			PriceScaled: 100_000, AmountCents: 100_000,
		}},
		opening: CashAccountView{OpeningDate: "2026-01-01", OpeningCents: 1_000_000},
	}
	quotes := map[string][]quotePoint{"600519": {{date: "2026-01-02", price: 100_000}}}
	result := computePortfolio(data, quotes, []string{"2026-01-01", "2026-01-02"})

	if len(result.positions) != 1 {
		t.Fatalf("positions = %+v", result.positions)
	}
	row := result.positions[0]
	if row.MemberID != nil || row.MemberName != "" || row.SharesScaled != 1_000_000 {
		t.Fatalf("unowned position = %+v", row)
	}
}

// 卖出成员没有对应买入归属时，按顺序从其他份额扣减，不产生负持仓。
func TestComputePortfolioPositionsSellFallsBackToOtherHolders(t *testing.T) {
	zhang := uint64(1)
	data := portfolioData{
		assets: []AssetView{{Symbol: "600519", Alias: "贵州茅台", Kind: domain.LedgerAssetStock}},
		trades: []TradeView{
			{
				Symbol: "600519", TradeDate: "2026-01-02", Direction: domain.LedgerTradeBuy,
				Status: domain.LedgerTradeConfirmed, SharesScaled: 1_000_000,
				PriceScaled: 100_000, AmountCents: 100_000,
			},
			{
				Symbol: "600519", TradeDate: "2026-01-03", Direction: domain.LedgerTradeSell,
				Status: domain.LedgerTradeConfirmed, SharesScaled: 400_000,
				PriceScaled: 100_000, AmountCents: 40_000,
				MemberID: memberIDPtr(zhang), MemberName: "张三",
			},
		},
		opening: CashAccountView{OpeningDate: "2026-01-01", OpeningCents: 1_000_000},
	}
	quotes := map[string][]quotePoint{"600519": {{date: "2026-01-02", price: 100_000}}}
	result := computePortfolio(data, quotes, []string{"2026-01-01", "2026-01-02", "2026-01-03"})

	if len(result.positions) != 1 {
		t.Fatalf("positions = %+v", result.positions)
	}
	row := result.positions[0]
	if row.MemberID != nil || row.SharesScaled != 600_000 {
		t.Fatalf("fallback position = %+v", row)
	}
}
