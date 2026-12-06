package service

import (
	"testing"

	"peak/libs/domain"
	bizerr "peak/libs/errors"
)

// 收益页各类记录都能带上成员归属，且删除成员后仍保留历史归属快照。
func TestReturnsRecordsMemberAttribution(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	member, err := svc.CreateMember(ctx, owner, "t", "配偶")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}
	stock, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"})
	if err != nil {
		t.Fatalf("create asset: %v", err)
	}

	trade, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 500_000, MemberID: &member.ID,
	})
	if err != nil {
		t.Fatalf("create trade: %v", err)
	}
	if trade.MemberID == nil || *trade.MemberID != member.ID || trade.MemberName != "配偶" {
		t.Fatalf("trade member = %+v", trade)
	}

	flow, err := svc.CreateCashFlow(ctx, owner, "t", CashFlowInput{
		FlowDate: "2026-01-02", Direction: domain.LedgerFlowIn, AmountCents: 2_000_000,
		Note: "年终奖", MemberID: &member.ID,
	})
	if err != nil {
		t.Fatalf("create cash flow: %v", err)
	}
	if flow.MemberID == nil || *flow.MemberID != member.ID || flow.MemberName != "配偶" {
		t.Fatalf("cash flow member = %+v", flow)
	}

	adjust, err := svc.CreateCashAdjustment(ctx, owner, "t", CashAdjustmentInput{
		Kind: domain.LedgerCashDividend, AdjustDate: "2026-01-06", AmountCents: 10_000,
		MemberID: &member.ID,
	})
	if err != nil {
		t.Fatalf("create cash adjustment: %v", err)
	}
	if adjust.MemberID == nil || *adjust.MemberID != member.ID || adjust.MemberName != "配偶" {
		t.Fatalf("adjust member = %+v", adjust)
	}

	// 场外基金按净值成交后补确认，成员归属要一起随行重封。
	fund, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "110011"})
	if err != nil {
		t.Fatalf("create fund: %v", err)
	}
	pending, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: fund.ID, TradeDate: "2026-01-07", Direction: domain.LedgerTradeBuy,
		SharesScaled: 100_000, UnknownPrice: true, MemberID: &member.ID,
	})
	if err != nil || pending.Status != domain.LedgerTradePendingNAV {
		t.Fatalf("pending trade = %+v, %v", pending, err)
	}
	confirmed, err := svc.ConfirmTradeNAV(ctx, owner, "t", pending.ID, 100_000)
	if err != nil {
		t.Fatalf("confirm nav: %v", err)
	}
	if confirmed.MemberName != "配偶" {
		t.Fatalf("confirmed member = %+v", confirmed)
	}

	// 列表读取走解密与行 MAC 校验，成员快照必须完整回读。
	if list, err := svc.ListTrades(ctx, owner); err != nil || list[0].MemberName != "配偶" {
		t.Fatalf("list trades = %+v, %v", list, err)
	}
	if list, err := svc.ListCashFlows(ctx, owner); err != nil || list[0].MemberName != "配偶" {
		t.Fatalf("list flows = %+v, %v", list, err)
	}
	if list, err := svc.ListCashAdjustments(ctx, owner); err != nil || list[0].MemberName != "配偶" {
		t.Fatalf("list adjustments = %+v, %v", list, err)
	}

	// 收益页持仓明细也要带上成员归属。
	view, err := svc.Returns(ctx, owner)
	if err != nil {
		t.Fatalf("returns: %v", err)
	}
	position := findPosition(t, view.Positions, "600519")
	if position.MemberID == nil || *position.MemberID != member.ID || position.MemberName != "配偶" {
		t.Fatalf("position member = %+v", position)
	}

	// 删除成员后历史记录仍展示当时的昵称快照。
	if err := svc.DeleteMember(ctx, owner, "t", member.ID); err != nil {
		t.Fatalf("delete member: %v", err)
	}
	if list, err := svc.ListTrades(ctx, owner); err != nil || list[0].MemberName != "配偶" {
		t.Fatalf("trades after member delete = %+v, %v", list, err)
	}
	view, err = svc.Returns(ctx, owner)
	if err != nil {
		t.Fatalf("returns after member delete: %v", err)
	}
	if position := findPosition(t, view.Positions, "600519"); position.MemberName != "配偶" {
		t.Fatalf("position member after delete = %+v", position)
	}
}

// 收益聚合按成员过滤：成员口径只含自己的交易/流水，且不继承期初现金与组合校准。
func TestReturnsRangeFiltersByMember(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	zhang, err := svc.CreateMember(ctx, owner, "t", "张三")
	if err != nil {
		t.Fatalf("create zhang: %v", err)
	}
	li, err := svc.CreateMember(ctx, owner, "t", "李四")
	if err != nil {
		t.Fatalf("create li: %v", err)
	}
	stock, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"})
	if err != nil {
		t.Fatalf("create stock: %v", err)
	}
	bank, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "000001"})
	if err != nil {
		t.Fatalf("create bank: %v", err)
	}
	if _, err := svc.SetCashAccount(ctx, owner, "t", CashAccountView{
		Currency: domain.LedgerCurrencyCNY, OpeningDate: "2026-01-01", OpeningCents: 9_999_999,
	}); err != nil {
		t.Fatalf("opening: %v", err)
	}
	for _, in := range []CashFlowInput{
		{FlowDate: "2026-01-02", Direction: domain.LedgerFlowIn, AmountCents: 1_000_000, MemberID: &zhang.ID},
		{FlowDate: "2026-01-02", Direction: domain.LedgerFlowIn, AmountCents: 500_000, MemberID: &li.ID},
	} {
		if _, err := svc.CreateCashFlow(ctx, owner, "t", in); err != nil {
			t.Fatalf("create flow: %v", err)
		}
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 500_000, MemberID: &zhang.ID,
	}); err != nil {
		t.Fatalf("zhang trade: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: bank.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 500_000, PriceScaled: 100_000, MemberID: &li.ID,
	}); err != nil {
		t.Fatalf("li trade: %v", err)
	}

	zhangView, err := svc.ReturnsRangeForMember(ctx, owner, "", "", &zhang.ID)
	if err != nil {
		t.Fatalf("zhang returns: %v", err)
	}
	if zhangView.CashCents != 500_000 || zhangView.RecordCount != 1 || zhangView.FlowCount != 1 {
		t.Fatalf("zhang view = %+v", zhangView)
	}
	if len(zhangView.Positions) != 1 || zhangView.Positions[0].Symbol != "600519" {
		t.Fatalf("zhang positions = %+v", zhangView.Positions)
	}
	if len(zhangView.AssetSeries) != 1 || zhangView.AssetSeries[0].Symbol != "600519" {
		t.Fatalf("zhang asset series = %+v", zhangView.AssetSeries)
	}

	liView, err := svc.ReturnsRangeForMember(ctx, owner, "", "", &li.ID)
	if err != nil {
		t.Fatalf("li returns: %v", err)
	}
	if liView.CashCents != 450_000 || len(liView.Positions) != 1 || liView.Positions[0].Symbol != "000001" {
		t.Fatalf("li view = %+v", liView)
	}

	unowned := uint64(0)
	unownedView, err := svc.ReturnsRangeForMember(ctx, owner, "", "", &unowned)
	if err != nil {
		t.Fatalf("unowned returns: %v", err)
	}
	if unownedView.CashCents != 0 || len(unownedView.Positions) != 0 {
		t.Fatalf("unowned view = %+v", unownedView)
	}

	all, err := svc.ReturnsRange(ctx, owner, "", "")
	if err != nil {
		t.Fatalf("all returns: %v", err)
	}
	if len(all.Positions) != 2 {
		t.Fatalf("all positions = %+v", all.Positions)
	}
}

func TestReturnsRecordsRejectUnknownMember(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	missing := uint64(999)
	stock, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"})
	if err != nil {
		t.Fatalf("create asset: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 500_000, MemberID: &missing,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("trade with missing member err = %v", err)
	}
	if _, err := svc.CreateCashFlow(ctx, owner, "t", CashFlowInput{
		FlowDate: "2026-01-02", Direction: domain.LedgerFlowIn, AmountCents: 2_000_000,
		MemberID: &missing,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("flow with missing member err = %v", err)
	}
	if _, err := svc.CreateCashAdjustment(ctx, owner, "t", CashAdjustmentInput{
		Kind: domain.LedgerCashDividend, AdjustDate: "2026-01-06", AmountCents: 10_000,
		MemberID: &missing,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("adjustment with missing member err = %v", err)
	}
}
