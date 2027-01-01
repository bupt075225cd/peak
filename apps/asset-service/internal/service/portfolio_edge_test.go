package service

import (
	"strings"
	"testing"

	"peak/libs/domain"
	bizerr "peak/libs/errors"
)

func TestAssetAndTradeValidationBranches(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()
	stranger := svc.OwnerRef(9)

	// 未授权时统一拦截。
	if _, err := svc.ListAssets(ctx, stranger); bizerr.CodeOf(err) != bizerr.CodeForbidden {
		t.Fatalf("list assets without consent err = %v", err)
	}
	if _, err := svc.ListTrades(ctx, stranger); bizerr.CodeOf(err) != bizerr.CodeForbidden {
		t.Fatalf("list trades without consent err = %v", err)
	}
	if _, err := svc.GetCashAccount(ctx, stranger); bizerr.CodeOf(err) != bizerr.CodeForbidden {
		t.Fatalf("cash account without consent err = %v", err)
	}

	longAlias := strings.Repeat("长", MaxNameLen+1)
	invalidAssets := []AssetInput{
		{Symbol: "CUSTOM-1", Kind: "crypto"},
		{Symbol: "CUSTOM-2", Kind: domain.LedgerAssetStock, Currency: "XYZ"},
		{Symbol: "CUSTOM-3", Kind: domain.LedgerAssetStock, Alias: longAlias},
		{Symbol: "CUSTOM-4", Kind: domain.LedgerAssetStock, Alias: "13800138000"},
		{Symbol: "CUSTOM-5", Kind: domain.LedgerAssetStock, Alias: "6222020202020202020"},
	}
	for _, in := range invalidAssets {
		if _, err := svc.CreateAsset(ctx, owner, "t", in); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("invalid asset %+v err = %v", in, err)
		}
	}

	custom, err := svc.CreateAsset(ctx, owner, "t", AssetInput{
		Symbol: "CUSTOM-OK", Kind: domain.LedgerAssetStock, Alias: "自定义持仓",
	})
	if err != nil || custom.Alias != "自定义持仓" {
		t.Fatalf("custom asset = %+v, %v", custom, err)
	}

	// 别名更新：空值、超长、直接标识均拒绝。
	empty := ""
	tooLong := longAlias
	phone := "13800138000"
	for _, patch := range []AssetPatchInput{{Alias: &empty}, {Alias: &tooLong}, {Alias: &phone}} {
		if _, err := svc.UpdateAsset(ctx, owner, "t", custom.ID, patch); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("invalid alias %v err = %v", patch.Alias, err)
		}
	}
	renamed := "新的别名"
	updated, err := svc.UpdateAsset(ctx, owner, "t", custom.ID, AssetPatchInput{Alias: &renamed})
	if err != nil || updated.Alias != "新的别名" || updated.Name != renamed {
		t.Fatalf("rename = %+v, %v", updated, err)
	}
	if _, err := svc.UpdateAsset(ctx, owner, "t", custom.ID+999, AssetPatchInput{Alias: &renamed}); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("update missing asset err = %v", err)
	}

	// 交易定位资产：ID 不存在、代码为空、代码不在库、按代码成功。
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: custom.ID + 999, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 100_000,
	}); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("trade missing asset err = %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 100_000,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("trade empty symbol err = %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		Symbol: "NOT-IN-LIB", TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 100_000,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("trade unknown symbol err = %v", err)
	}
	bySymbol, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		Symbol: "custom-ok", TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 100_000,
	})
	if err != nil || bySymbol.AssetID != custom.ID {
		t.Fatalf("trade by symbol = %+v, %v", bySymbol, err)
	}

	// 备注含直接标识或超长时拒绝。
	longNote := strings.Repeat("备", MaxReturnNoteLen+1)
	for _, note := range []string{longNote, "电话 13800138000"} {
		if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
			AssetID: custom.ID, TradeDate: "2026-01-06", Direction: domain.LedgerTradeBuy,
			SharesScaled: 1_000_000, PriceScaled: 100_000, Note: note,
		}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("invalid note err = %v", err)
		}
	}

	// 归档资产按代码录入也应拒绝。
	archived := true
	if _, err := svc.UpdateAsset(ctx, owner, "t", custom.ID, AssetPatchInput{Archived: &archived}); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		Symbol: "CUSTOM-OK", TradeDate: "2026-01-07", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 100_000,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("archived trade by symbol err = %v", err)
	}

	// 场外基金按净值成交时不接受费用。
	otc, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "110011"})
	if err != nil {
		t.Fatalf("otc asset: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: otc.ID, TradeDate: "2026-01-08", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, UnknownPrice: true, FeeCents: 100,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("pending nav with fee err = %v", err)
	}
}

func TestAssetKindOverrideAndChange(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	// 字典中 510300 为场内基金；LOF 等场内/场外双挂牌代码允许用户显式指定场外基金。
	otc, err := svc.CreateAsset(ctx, owner, "t", AssetInput{
		Symbol: "510300", Kind: domain.LedgerAssetFundOTC,
	})
	if err != nil || otc.Kind != domain.LedgerAssetFundOTC || otc.KindLabel != "场外基金" {
		t.Fatalf("explicit kind asset = %+v, %v", otc, err)
	}
	// 显式传入非法类别时不再被字典静默覆盖。
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{
		Symbol: "000001", Kind: "crypto",
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("invalid explicit kind err = %v", err)
	}
	// 未传类别时沿用字典类别。
	defaulted, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "000001"})
	if err != nil || defaulted.Kind != domain.LedgerAssetStock {
		t.Fatalf("default kind asset = %+v, %v", defaulted, err)
	}

	// 已有小数份额交易的场外基金不能改为场内基金；改为现金或非法类别同样拒绝。
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: otc.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 12_738_200, PriceScaled: 15_682,
	}); err != nil {
		t.Fatalf("fractional otc trade: %v", err)
	}
	etf := domain.LedgerAssetETF
	if _, err := svc.UpdateAsset(ctx, owner, "t", otc.ID, AssetPatchInput{Kind: &etf}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("change kind with fractional trades err = %v", err)
	}
	cash := domain.LedgerAssetCash
	if _, err := svc.UpdateAsset(ctx, owner, "t", otc.ID, AssetPatchInput{Kind: &cash}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("change kind to cash with trades err = %v", err)
	}
	invalid := "crypto"
	if _, err := svc.UpdateAsset(ctx, owner, "t", otc.ID, AssetPatchInput{Kind: &invalid}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("change kind invalid err = %v", err)
	}

	// 整数份额的交易可改为场内基金。
	bond, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "019547"})
	if err != nil || bond.Kind != domain.LedgerAssetBond {
		t.Fatalf("bond asset = %+v, %v", bond, err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: bond.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 100_000,
	}); err != nil {
		t.Fatalf("bond trade: %v", err)
	}
	updated, err := svc.UpdateAsset(ctx, owner, "t", bond.ID, AssetPatchInput{Kind: &etf})
	if err != nil || updated.Kind != domain.LedgerAssetETF {
		t.Fatalf("change kind to etf = %+v, %v", updated, err)
	}

	// 待确认净值的场外申购不能改为非场外基金。
	pendingAsset, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "110011"})
	if err != nil {
		t.Fatalf("pending asset: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: pendingAsset.ID, TradeDate: "2026-01-06", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_234_500, UnknownPrice: true,
	}); err != nil {
		t.Fatalf("pending nav trade: %v", err)
	}
	if _, err := svc.UpdateAsset(ctx, owner, "t", pendingAsset.ID, AssetPatchInput{Kind: &etf}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("change kind with pending nav err = %v", err)
	}
	// 无交易的资产可直接改类别。
	untraded, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "CUSTOM-FUND", Kind: domain.LedgerAssetETF})
	if err != nil {
		t.Fatalf("untraded asset: %v", err)
	}
	otcKind := domain.LedgerAssetFundOTC
	if changed, err := svc.UpdateAsset(ctx, owner, "t", untraded.ID, AssetPatchInput{Kind: &otcKind}); err != nil || changed.Kind != domain.LedgerAssetFundOTC {
		t.Fatalf("change untraded kind = %+v, %v", changed, err)
	}
}

func TestSeriesTrimAndDownsample(t *testing.T) {
	points := []ReturnsPoint{
		{Date: "2026-01-01", ValueCents: 1},
		{Date: "2026-01-02", ValueCents: 2},
		{Date: "2026-01-03", ValueCents: 3},
		{Date: "2026-01-04", ValueCents: 4},
		{Date: "2026-01-05", ValueCents: 5},
	}

	if trimmed := trimPoints(points, "2026-01-03"); len(trimmed) != 3 || trimmed[0].Date != "2026-01-03" {
		t.Fatalf("trim middle = %+v", trimmed)
	}
	if trimmed := trimPoints(points, "2026-01-01"); len(trimmed) != len(points) {
		t.Fatalf("trim start = %+v", trimmed)
	}
	if trimmed := trimPoints(points, "2026-02-01"); trimmed != nil {
		t.Fatalf("trim after end = %+v", trimmed)
	}

	if got := downsample(points, 2); len(got) != len(points) {
		t.Fatalf("downsample small limit = %+v", got)
	}
	if got := downsample(points, 10); len(got) != len(points) {
		t.Fatalf("downsample noop = %+v", got)
	}
	if got := downsample(points, 3); len(got) != 3 || got[0].Date != "2026-01-01" || got[len(got)-1].Date != "2026-01-05" {
		t.Fatalf("downsample = %+v", got)
	}
}
