package service

import (
	"testing"
	"time"

	"peak/libs/domain"
	bizerr "peak/libs/errors"
)

// testSymbols 测试固定字典：生产环境不再内置种子，字典由检索结果按需缓存。
var testSymbols = []domain.MarketSymbol{
	{Symbol: "600519", Name: "贵州茅台", Kind: domain.LedgerAssetStock, Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY},
	{Symbol: "000001", Name: "平安银行", Kind: domain.LedgerAssetStock, Market: domain.LedgerMarketSZ, Currency: domain.LedgerCurrencyCNY},
	{Symbol: "510300", Name: "沪深300ETF", Kind: domain.LedgerAssetETF, Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY},
	{Symbol: "110011", Name: "易方达优质精选", Kind: domain.LedgerAssetFundOTC, Market: domain.LedgerMarketOTC, Currency: domain.LedgerCurrencyCNY},
	{Symbol: "019547", Name: "22附息国债", Kind: domain.LedgerAssetBond, Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY},
	{Symbol: "CASH", Name: "现金", Kind: domain.LedgerAssetCash, Market: domain.LedgerMarketOTC, Currency: domain.LedgerCurrencyCNY},
}

// seedService 准备测试字典，供资产/交易用例复用。
func seedService(t *testing.T) (*Service, string) {
	t.Helper()
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	rows := make([]domain.MarketSymbol, len(testSymbols))
	copy(rows, testSymbols)
	if err := svc.repo.UpsertSymbols(ctx, rows); err != nil {
		t.Fatalf("seed symbols: %v", err)
	}
	return svc, owner
}

func TestAssetLibraryLifecycle(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	hits, err := svc.SearchSymbols(ctx, "600519")
	if err != nil || len(hits) != 1 || hits[0].Kind != domain.LedgerAssetStock {
		t.Fatalf("search = %+v, %v", hits, err)
	}

	asset, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"})
	if err != nil {
		t.Fatalf("create asset: %v", err)
	}
	if asset.Name != "贵州茅台" || asset.Kind != domain.LedgerAssetStock || asset.Alias != "贵州茅台" {
		t.Fatalf("asset = %+v", asset)
	}
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("duplicate err = %v", err)
	}
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "bad symbol!"}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("bad symbol err = %v", err)
	}

	custom, err := svc.CreateAsset(ctx, owner, "t", AssetInput{
		Symbol: "MY-01", Kind: domain.LedgerAssetStock, Alias: "自选标的",
	})
	if err != nil || custom.Alias != "自选标的" || custom.Name != "自选标的" {
		t.Fatalf("custom asset = %+v, %v", custom, err)
	}

	archived := true
	updated, err := svc.UpdateAsset(ctx, owner, "t", custom.ID, AssetPatchInput{Archived: &archived})
	if err != nil || !updated.Archived {
		t.Fatalf("archive = %+v, %v", updated, err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: custom.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 100_000,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("archived trade err = %v", err)
	}

	// 跨主体隔离：他人看不到该资产。
	other := svc.OwnerRef(2)
	if _, err := svc.AcceptConsent(ctx, other, domain.LedgerConsentPolicyVersion, "127.0.0.1", "t"); err != nil {
		t.Fatalf("consent other: %v", err)
	}
	if list, _ := svc.ListAssets(ctx, other); len(list) != 0 {
		t.Fatalf("cross-owner assets = %d", len(list))
	}
}

func TestTradeValidationAndPendingNAV(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	stock, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"})
	if err != nil {
		t.Fatalf("stock: %v", err)
	}
	otc, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "110011"})
	if err != nil || otc.Kind != domain.LedgerAssetFundOTC {
		t.Fatalf("otc = %+v, %v", otc, err)
	}

	cases := []struct {
		name string
		in   TradeInput
	}{
		{"bad direction", TradeInput{AssetID: stock.ID, TradeDate: "2026-01-05", Direction: "move", SharesScaled: 1_000_000, PriceScaled: 100_000}},
		{"fractional stock", TradeInput{AssetID: stock.ID, TradeDate: "2026-01-05", Direction: "buy", SharesScaled: 5_000, PriceScaled: 100_000}},
		{"zero price", TradeInput{AssetID: stock.ID, TradeDate: "2026-01-05", Direction: "buy", SharesScaled: 1_000_000}},
		{"future date", TradeInput{AssetID: stock.ID, TradeDate: "2999-01-01", Direction: "buy", SharesScaled: 1_000_000, PriceScaled: 100_000}},
		{"unknown price on stock", TradeInput{AssetID: stock.ID, TradeDate: "2026-01-05", Direction: "buy", SharesScaled: 1_000_000, UnknownPrice: true}},
		{"oversell", TradeInput{AssetID: stock.ID, TradeDate: "2026-01-05", Direction: "sell", SharesScaled: 1_000_000, PriceScaled: 100_000}},
	}
	for _, tc := range cases {
		if _, err := svc.CreateTrade(ctx, owner, "t", tc.in); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("%s err = %v", tc.name, err)
		}
	}

	buy, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 500_000, FeeCents: 500,
	})
	if err != nil || buy.AmountCents != 500_000 || buy.Status != domain.LedgerTradeConfirmed {
		t.Fatalf("buy = %+v, %v", buy, err)
	}
	sell, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-06", Direction: domain.LedgerTradeSell,
		SharesScaled: 400_000, PriceScaled: 600_000,
	})
	if err != nil || sell.AmountCents != 240_000 {
		t.Fatalf("sell = %+v, %v", sell, err)
	}

	pending, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: otc.ID, TradeDate: "2026-01-07", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, UnknownPrice: true,
	})
	if err != nil || pending.Status != domain.LedgerTradePendingNAV || pending.PriceScaled != 0 {
		t.Fatalf("pending = %+v, %v", pending, err)
	}
	if _, err := svc.ConfirmTradeNAV(ctx, owner, "t", pending.ID, 0); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("bad nav err = %v", err)
	}
	confirmed, err := svc.ConfirmTradeNAV(ctx, owner, "t", pending.ID, 15_000)
	if err != nil || confirmed.Status != domain.LedgerTradeConfirmed || confirmed.AmountCents != 15_000 {
		t.Fatalf("confirmed = %+v, %v", confirmed, err)
	}
	if _, err := svc.ConfirmTradeNAV(ctx, owner, "t", pending.ID, 15_000); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("double confirm err = %v", err)
	}

	if err := svc.DeleteTrade(ctx, owner, "t", sell.ID); err != nil {
		t.Fatalf("delete trade: %v", err)
	}
	if err := svc.DeleteTrade(ctx, owner, "t", sell.ID); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("delete missing err = %v", err)
	}
}

func TestReturnsAutoValuation(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	stock, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"})
	if err != nil {
		t.Fatalf("asset: %v", err)
	}
	if _, err := svc.CreateCashFlow(ctx, owner, "t", CashFlowInput{
		FlowDate: "2026-01-02", Direction: domain.LedgerFlowIn, AmountCents: 1_000_000,
	}); err != nil {
		t.Fatalf("flow: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 500_000,
	}); err != nil {
		t.Fatalf("buy: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-06", Direction: domain.LedgerTradeSell,
		SharesScaled: 400_000, PriceScaled: 600_000,
	}); err != nil {
		t.Fatalf("sell: %v", err)
	}

	view, err := svc.Returns(ctx, owner)
	if err != nil {
		t.Fatalf("returns: %v", err)
	}
	if view.CashCents != 740_000 {
		t.Fatalf("cash = %d", view.CashCents)
	}
	if len(view.Positions) != 1 || view.Positions[0].SharesScaled != 600_000 {
		t.Fatalf("positions = %+v", view.Positions)
	}
	if view.RecordCount != 2 || view.FlowCount != 1 || view.PendingTrades != 0 {
		t.Fatalf("counts = %d/%d/%d", view.RecordCount, view.FlowCount, view.PendingTrades)
	}
	if len(view.Series) < 2 || view.TWR == nil {
		t.Fatalf("series = %d, twr = %v", len(view.Series), view.TWR)
	}
	if len(view.AssetSeries) != 1 || view.AssetSeries[0].Symbol != "600519" || len(view.AssetSeries[0].Series) < 2 {
		t.Fatalf("asset series = %+v", view.AssetSeries)
	}
	trimmed, err := svc.ReturnsRange(ctx, owner, "2026-01-06", "")
	if err != nil {
		t.Fatalf("trimmed returns: %v", err)
	}
	if len(trimmed.AssetSeries) != 1 || trimmed.AssetSeries[0].Series[0].Date != "2026-01-06" {
		t.Fatalf("trimmed asset series = %+v", trimmed.AssetSeries)
	}
	if view.LastQuoteDate == "" || view.QuoteProvider != "mock" {
		t.Fatalf("quote state = %q/%q", view.LastQuoteDate, view.QuoteProvider)
	}
	last := view.Series[len(view.Series)-1]
	if last.ValueCents != view.AssetCents || last.CumulativeReturnCents != view.CumulativeReturnCents {
		t.Fatalf("totals mismatch: %+v vs %d/%d", last, view.AssetCents, view.CumulativeReturnCents)
	}
	if want := view.AssetCents - 1_000_000; view.CumulativeReturnCents != want {
		t.Fatalf("cumulative = %d, want %d", view.CumulativeReturnCents, want)
	}
	if view.FirstDate != "2026-01-02" {
		t.Fatalf("first date = %q", view.FirstDate)
	}
}

func TestReturnsOpeningCashIsCapital(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	stock, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"})
	if err != nil {
		t.Fatalf("asset: %v", err)
	}
	if _, err := svc.SetCashAccount(ctx, owner, "t", CashAccountView{
		Currency: domain.LedgerCurrencyCNY, OpeningDate: "2026-01-02", OpeningCents: 1_000_000,
	}); err != nil {
		t.Fatalf("opening: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 500_000,
	}); err != nil {
		t.Fatalf("buy: %v", err)
	}

	view, err := svc.Returns(ctx, owner)
	if err != nil {
		t.Fatalf("returns: %v", err)
	}
	// 期初现金属于本金，不应计入累计收益。
	if want := view.AssetCents - 1_000_000; view.CumulativeReturnCents != want {
		t.Fatalf("cumulative = %d, want %d", view.CumulativeReturnCents, want)
	}
	first := view.Series[0]
	if first.Date != "2026-01-02" || first.ValueCents != 1_000_000 || first.CumulativeReturnCents != 0 {
		t.Fatalf("first point = %+v", first)
	}
}

func TestReturnsOpeningCashAfterFirstTradeIsCapital(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	stock, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"})
	if err != nil {
		t.Fatalf("asset: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 500_000,
	}); err != nil {
		t.Fatalf("buy: %v", err)
	}
	// 期初日期晚于首笔交易时，期初现金仍应从曲线起点作为现金基数，而不是在当日覆盖现金。
	if _, err := svc.SetCashAccount(ctx, owner, "t", CashAccountView{
		Currency: domain.LedgerCurrencyCNY, OpeningDate: "2026-01-06", OpeningCents: 1_000_000,
	}); err != nil {
		t.Fatalf("opening: %v", err)
	}

	view, err := svc.Returns(ctx, owner)
	if err != nil {
		t.Fatalf("returns: %v", err)
	}
	if want := view.AssetCents - 1_000_000; view.CumulativeReturnCents != want {
		t.Fatalf("cumulative = %d, want %d", view.CumulativeReturnCents, want)
	}
	for _, point := range view.Series {
		if point.ValueCents < 0 {
			t.Fatalf("negative portfolio value: %+v", point)
		}
	}
}

func TestCashAdjustmentAndOverride(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	stock, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"})
	if err != nil {
		t.Fatalf("asset: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 500_000,
	}); err != nil {
		t.Fatalf("buy: %v", err)
	}
	adjust, err := svc.CreateCashAdjustment(ctx, owner, "t", CashAdjustmentInput{
		Symbol: "600519", Kind: domain.LedgerCashDividend, AdjustDate: "2026-01-06", AmountCents: 10_000,
	})
	if err != nil || adjust.AmountCents != 10_000 {
		t.Fatalf("adjustment = %+v, %v", adjust, err)
	}
	if _, err := svc.CreateCashAdjustment(ctx, owner, "t", CashAdjustmentInput{
		Symbol: "600519", Kind: "bad", AdjustDate: "2026-01-06", AmountCents: 10_000,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("bad kind err = %v", err)
	}

	override, err := svc.UpsertValuation(ctx, owner, "t", ValuationInput{
		ValueDate: "2026-01-07", ValueCents: 123_456, Reason: domain.LedgerAdjustMissingQuote,
	})
	if err != nil || override.Reason != domain.LedgerAdjustMissingQuote {
		t.Fatalf("override = %+v, %v", override, err)
	}
	view, err := svc.Returns(ctx, owner)
	if err != nil {
		t.Fatalf("returns: %v", err)
	}
	if len(view.OverrideDates) != 1 || view.OverrideDates[0] != "2026-01-07" {
		t.Fatalf("override dates = %+v", view.OverrideDates)
	}
	// 校准值覆盖当日自动市值。
	for _, point := range view.Series {
		if point.Date == "2026-01-07" && point.ValueCents != 123_456 {
			t.Fatalf("override not applied: %+v", point)
		}
	}

	other := svc.OwnerRef(2)
	if _, err := svc.AcceptConsent(ctx, other, domain.LedgerConsentPolicyVersion, "127.0.0.1", "t"); err != nil {
		t.Fatalf("consent other: %v", err)
	}
	if err := svc.DeleteCashAdjustment(ctx, other, "t", adjust.ID); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("cross-owner adjust delete err = %v", err)
	}
	if err := svc.DeleteCashAdjustment(ctx, owner, "t", adjust.ID); err != nil {
		t.Fatalf("delete adjustment: %v", err)
	}
}

func TestEnsureQuotesIdempotent(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"}); err != nil {
		t.Fatalf("asset: %v", err)
	}
	if err := svc.EnsureQuotes(ctx, []string{"600519"}, "2026-01-01", "2026-01-10"); err != nil {
		t.Fatalf("ensure quotes: %v", err)
	}
	rows, err := svc.repo.ListQuotes(ctx, []string{"600519"}, "2026-01-01", "2026-01-10")
	if err != nil || len(rows) == 0 {
		t.Fatalf("quotes = %d, %v", len(rows), err)
	}
	first := len(rows)
	// 再跑一次不应产生重复行（唯一键 + 只补缺口）。
	if err := svc.EnsureQuotes(ctx, []string{"600519"}, "2026-01-01", "2026-01-10"); err != nil {
		t.Fatalf("ensure again: %v", err)
	}
	rows, _ = svc.repo.ListQuotes(ctx, []string{"600519"}, "2026-01-01", "2026-01-10")
	if len(rows) != first {
		t.Fatalf("duplicated quotes: %d -> %d", first, len(rows))
	}
	status, err := svc.MarketStatus(ctx, owner)
	if err != nil || status.TrackedSymbols != 1 || status.Provider != "mock" {
		t.Fatalf("status = %+v, %v", status, err)
	}
}

func TestEnsureQuotesReplacesOfflineHistory(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"}); err != nil {
		t.Fatalf("asset: %v", err)
	}
	// 默认 mock 来源先写入离线行情。
	if err := svc.EnsureQuotes(ctx, []string{"600519"}, "2026-01-05", "2026-01-09"); err != nil {
		t.Fatalf("ensure mock quotes: %v", err)
	}

	// 切换到真实来源后，mock 历史点视为缺失并由真实来源覆盖。
	svc.SetQuoteProvider(&quoteSourceProvider{name: "tencent", source: "tencent", price: 1_234_500})
	if err := svc.EnsureQuotes(ctx, []string{"600519"}, "2026-01-05", "2026-01-09"); err != nil {
		t.Fatalf("ensure real quotes: %v", err)
	}
	rows, err := svc.repo.ListQuotes(ctx, []string{"600519"}, "2026-01-05", "2026-01-09")
	if err != nil || len(rows) != 5 {
		t.Fatalf("quotes = %d, %v", len(rows), err)
	}
	for _, row := range rows {
		if row.Source != "tencent" || row.PriceScaled != 1_234_500 {
			t.Fatalf("row not replaced: %+v", row)
		}
	}
}

func TestEnsureQuotesExcludesTodayBeforeReady(t *testing.T) {
	svc, _ := seedService(t)
	ctx := t.Context()
	// 2026-12-04 为周五，便于验证当天是否纳入抓取。
	svc.now = func() time.Time { return time.Date(2026, 12, 4, 10, 0, 0, 0, ledgerZone) }
	provider := &quoteSourceProvider{name: "tencent", source: "tencent", price: 1_000_000}
	svc.SetQuoteProvider(provider)

	// 10:00 尚未到行情就绪时刻，抓取区间应止于昨天。
	if err := svc.EnsureQuotes(ctx, []string{"600519"}, "2026-11-30", "2026-12-04"); err != nil {
		t.Fatalf("ensure before ready: %v", err)
	}
	if provider.to != "2026-12-03" {
		t.Fatalf("fetch end before ready = %q, want 2026-12-03", provider.to)
	}

	// 21:00 后今天已有收盘价，重新纳入抓取范围。
	svc.now = func() time.Time { return time.Date(2026, 12, 4, 21, 0, 0, 0, ledgerZone) }
	if err := svc.EnsureQuotes(ctx, []string{"600519"}, "2026-12-04", "2026-12-04"); err != nil {
		t.Fatalf("ensure after ready: %v", err)
	}
	if provider.from != "2026-12-04" || provider.to != "2026-12-04" {
		t.Fatalf("fetch range after ready = %s..%s", provider.from, provider.to)
	}
}

func TestQuoteCutoff(t *testing.T) {
	svc := &Service{
		now:  func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, ledgerZone) },
		opts: Options{QuoteReadyAt: defaultQuoteReadyAt},
	}
	today := time.Date(2026, 12, 5, 0, 0, 0, 0, ledgerZone)
	if got := svc.quoteCutoff(today); !got.Equal(today.AddDate(0, 0, -1)) {
		t.Fatalf("cutoff before ready = %v", got)
	}
	older := today.AddDate(0, 0, -5)
	if got := svc.quoteCutoff(older); !got.Equal(older) {
		t.Fatalf("cutoff for past day = %v", got)
	}
	svc.now = func() time.Time { return time.Date(2026, 12, 5, 21, 0, 0, 0, ledgerZone) }
	if got := svc.quoteCutoff(today); !got.Equal(today) {
		t.Fatalf("cutoff after ready = %v", got)
	}
}
