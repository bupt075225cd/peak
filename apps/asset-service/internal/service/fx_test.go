package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"peak/apps/asset-service/internal/marketdata"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
)

// failingFxProvider 模拟汇率上游不可用。
type failingFxProvider struct{}

func (failingFxProvider) Name() string { return "failing" }
func (failingFxProvider) FetchDaily(context.Context, []string, time.Time, time.Time) ([]marketdata.FxRate, error) {
	return nil, errors.New("upstream down")
}

func TestFxCentsRoundingAndHelpers(t *testing.T) {
	cases := []struct {
		cents, rate, want int64
	}{
		{0, 7_000_000, 0},
		{100, 7_000_000, 700},
		{1, 7_000_000, 7},
		{1, 500_000, 1},   // 0.5 分四舍五入
		{1, 499_999, 0},   // 0.499999 分舍去
		{-1, 500_000, -1}, // 负数对称取整
		{-100, 7_000_000, -700},
		{100, 0, 0},
	}
	for _, tc := range cases {
		if got := fxCents(tc.cents, tc.rate); got != tc.want {
			t.Fatalf("fxCents(%d, %d) = %d; want %d", tc.cents, tc.rate, got, tc.want)
		}
	}
	got := uniqueFxQuotes([]string{"usd", "", "CNY", "USD", "JPY", "hkd"})
	if len(got) != 3 || got[0] != "HKD" || got[1] != "JPY" || got[2] != "USD" {
		t.Fatalf("uniqueFxQuotes = %+v", got)
	}
	if normalizeCurrency(" ") != domain.LedgerCurrencyCNY {
		t.Fatal("empty currency should normalize to CNY")
	}
	if shiftLedgerDate("2026-01-01", -14) != "2025-12-18" {
		t.Fatal("shiftLedgerDate mismatch")
	}
	if fxCents(1<<62, 1<<40) != 9223372036854775807 {
		t.Fatal("overflow should cap at max int64")
	}
}

func TestSummaryConvertsForeignItemsToCNY(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)

	if _, err := svc.CreateItem(ctx, owner, "t", ItemInput{
		Name: "人民币活期", Category: domain.LedgerCategoryLiquid, SubType: "bank_current",
		AmountCents: 100_00, Currency: domain.LedgerCurrencyCNY, RiskType: domain.LedgerRiskCash,
	}); err != nil {
		t.Fatalf("create cny item: %v", err)
	}
	if _, err := svc.CreateItem(ctx, owner, "t", ItemInput{
		Name: "美元存款", Category: domain.LedgerCategoryLiquid, SubType: "bank_current",
		AmountCents: 100_00, Currency: domain.LedgerCurrencyUSD, RiskType: domain.LedgerRiskCash,
	}); err != nil {
		t.Fatalf("create usd item: %v", err)
	}

	summary, err := svc.Summary(ctx, owner, nil)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	// mock USD=7.0：100 元 + 100 美元 = 10000 + 70000 = 80000 分。
	if summary.TotalAssetCents != 800_00 || summary.NetAssetCents != 800_00 {
		t.Fatalf("summary totals = %+v", summary)
	}
	if !summary.HasForeign || summary.FxRateDate == "" {
		t.Fatalf("summary fx meta = %+v", summary)
	}
	var groupAmount, childAmount, bucketAmount int64
	for _, g := range summary.Groups {
		if g.Category == domain.LedgerCategoryLiquid {
			groupAmount = g.AmountCents
			for _, c := range g.Children {
				childAmount += c.AmountCents
			}
		}
	}
	for _, b := range summary.MoneyBuckets {
		if b.Key == domain.LedgerRiskCash {
			bucketAmount = b.AmountCents
		}
	}
	if groupAmount != 800_00 || childAmount != 800_00 || bucketAmount != 800_00 {
		t.Fatalf("converted breakdown = group %d child %d bucket %d", groupAmount, childAmount, bucketAmount)
	}

	// 当月快照应与汇总同为人民币口径。
	snaps, err := svc.Snapshots(ctx, owner, time.Now().In(ledgerZone).Format("2006"))
	if err != nil || len(snaps) == 0 {
		t.Fatalf("snapshots = %+v, %v", snaps, err)
	}
	if snaps[len(snaps)-1].Payload.TotalAssetCents != 800_00 {
		t.Fatalf("snapshot total = %+v", snaps[len(snaps)-1].Payload)
	}

	// 列表：单行返回折算金额，合计与汇总一致。
	list, err := svc.ListItems(ctx, owner, ItemFilter{Limit: 10})
	if err != nil {
		t.Fatalf("list items: %v", err)
	}
	if list.SumCents != 800_00 || !list.HasForeign || list.FxRateDate == "" {
		t.Fatalf("list meta = sum %d foreign %v date %q", list.SumCents, list.HasForeign, list.FxRateDate)
	}
	for _, item := range list.Items {
		if item.AmountCNYCents == nil {
			t.Fatalf("item missing amount_cny_cents: %+v", item)
		}
		if item.Currency == domain.LedgerCurrencyUSD && *item.AmountCNYCents != 700_00 {
			t.Fatalf("usd item cny = %d", *item.AmountCNYCents)
		}
		if item.Currency == domain.LedgerCurrencyCNY && *item.AmountCNYCents != 100_00 {
			t.Fatalf("cny item cny = %d", *item.AmountCNYCents)
		}
	}
}

func TestForeignItemFailsWithoutRate(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	svc.SetFxProvider(failingFxProvider{})

	_, err := svc.CreateItem(ctx, owner, "t", ItemInput{
		Name: "美元存款", Category: domain.LedgerCategoryLiquid, SubType: "bank_current",
		AmountCents: 100_00, Currency: domain.LedgerCurrencyUSD, RiskType: domain.LedgerRiskCash,
	})
	if bizerr.CodeOf(err) != bizerr.CodeUpstream {
		t.Fatalf("foreign item without rate err = %v", err)
	}

	// 纯人民币条目不受汇率不可用影响。
	if _, err := svc.CreateItem(ctx, owner, "t", ItemInput{
		Name: "人民币活期", Category: domain.LedgerCategoryLiquid, SubType: "bank_current",
		AmountCents: 100_00, Currency: domain.LedgerCurrencyCNY, RiskType: domain.LedgerRiskCash,
	}); err != nil {
		t.Fatalf("cny item should succeed: %v", err)
	}
	summary, err := svc.Summary(ctx, owner, nil)
	if err != nil || summary.TotalAssetCents != 100_00 || summary.HasForeign {
		t.Fatalf("cny summary = %+v, %v", summary, err)
	}
}

func TestFxConverterStaleRateRejected(t *testing.T) {
	svc, _ := newService(t)
	ctx, _ := consented(t, svc)
	svc.SetFxProvider(failingFxProvider{})

	// 手动写入一条很旧的汇率，刷新失败后应明确报过期，而不是按面值计算。
	old := shiftLedgerDate(svc.businessToday(), -30)
	if err := svc.repo.UpsertFxRates(ctx, []domain.LedgerFxRate{{
		Quote: domain.LedgerCurrencyUSD, RateDate: old, RateMicros: 7_000_000, Source: "test",
		FetchedAt: svc.nowUTC(),
	}}); err != nil {
		t.Fatalf("seed fx: %v", err)
	}
	conv, err := svc.loadFxConverter(ctx, svc.repo, []string{domain.LedgerCurrencyUSD})
	if err == nil || conv != nil || bizerr.CodeOf(err) != bizerr.CodeUpstream {
		t.Fatalf("stale rate should fail, conv=%v err=%v", conv, err)
	}
	if err.Error() == "" {
		t.Fatal("stale rate error should have message")
	}
}

func TestReturnsConvertForeignAssetAndTradeList(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()
	svc.SetQuoteProvider(&quoteSourceProvider{name: "test", source: "test", price: 1_000_000})

	asset, err := svc.CreateAsset(ctx, owner, "t", AssetInput{
		Symbol: "AAPL", Alias: "苹果", Kind: domain.LedgerAssetStock,
		Market: domain.LedgerMarketUS, Currency: domain.LedgerCurrencyUSD,
	})
	if err != nil {
		t.Fatalf("create usd asset: %v", err)
	}
	if _, err := svc.SetCashAccount(ctx, owner, "t", CashAccountView{
		Currency: domain.LedgerCurrencyCNY, OpeningDate: "2026-01-01", OpeningCents: 10_000_000,
	}); err != nil {
		t.Fatalf("set cash: %v", err)
	}
	trade, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: asset.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 100_0000, PriceScaled: 1_000_000, FeeCents: 1000,
	})
	if err != nil {
		t.Fatalf("create usd trade: %v", err)
	}
	// 交易金额按原币记：100 股 × 100 美元 = 10000 美元 = 1_000_000 分；费用单独字段。
	if trade.AmountCents != 1_000_000 || trade.FeeCents != 1000 {
		t.Fatalf("stored trade = %+v", trade)
	}

	trades, err := svc.ListTrades(ctx, owner)
	if err != nil || len(trades) != 1 {
		t.Fatalf("list trades = %+v, %v", trades, err)
	}
	if trades[0].AmountCNYCents == nil || *trades[0].AmountCNYCents != 700_0000 ||
		trades[0].FeeCNYCents == nil || *trades[0].FeeCNYCents != 7000 ||
		trades[0].PriceCNYScaled == nil || *trades[0].PriceCNYScaled != 7_000_000 {
		t.Fatalf("enriched trade = %+v", trades[0])
	}

	view, err := svc.Returns(ctx, owner)
	if err != nil {
		t.Fatalf("returns: %v", err)
	}
	if !view.HasForeign || view.FxRateDate == "" {
		t.Fatalf("returns fx meta = %+v", view)
	}
	if len(view.Positions) != 1 {
		t.Fatalf("positions = %+v", view.Positions)
	}
	pos := view.Positions[0]
	// 汇率 7.0：市值 100 股 × 100 美元 × 7 = 70000 元；成本 = 10000 美元 + 10 美元费用 → 70070 元。
	if pos.ValueCents != 7_000_000 || pos.CostCents != 7_007_000 || pos.PnLCents != -7_000 {
		t.Fatalf("converted position = %+v", pos)
	}
	// 现金：期初 100000 元 - 买入 70000 元 - 费用 70 元 = 29930 元。
	if view.CashCents != 10_000_000-7_000_000-7_000 {
		t.Fatalf("converted cash = %d", view.CashCents)
	}
	if view.AssetCents != pos.ValueCents+view.CashCents {
		t.Fatalf("asset = %d, position+cash = %d", view.AssetCents, pos.ValueCents+view.CashCents)
	}
}

func TestFxHistoryRateAtAndMissing(t *testing.T) {
	h := &fxHistory{
		dates: map[string][]string{"USD": {"2026-12-01", "2026-12-03"}},
		rates: map[string][]int64{"USD": {7_000_000, 7_200_000}},
	}
	if rate, ok := h.rateAt("USD", "2026-12-02"); !ok || rate != 7_000_000 {
		t.Fatalf("rateAt prior = %d, %v", rate, ok)
	}
	if rate, ok := h.rateAt("USD", "2026-12-04"); !ok || rate != 7_200_000 {
		t.Fatalf("rateAt latest = %d, %v", rate, ok)
	}
	if _, ok := h.rateAt("USD", "2026-11-30"); ok {
		t.Fatal("before earliest should be missing")
	}
	if _, ok := h.rateAt("EUR", "2026-12-04"); ok {
		t.Fatal("unknown quote should be missing")
	}
	if h.dateAt("USD", "2026-12-02") != "2026-12-01" || h.dateAt("USD", "2026-12-03") != "2026-12-03" {
		t.Fatal("dateAt mismatch")
	}
	if _, err := h.convertCents(100, "EUR", "2026-12-02"); bizerr.CodeOf(err) != bizerr.CodeUpstream {
		t.Fatalf("missing rate convert err = %v", err)
	}
	if got, err := h.convertCents(100, "USD", "2026-12-02"); err != nil || got != 700 {
		t.Fatalf("convert = %d, %v", got, err)
	}
}

func TestLoadFxConverterUsesMockWithoutRefreshForFreshRates(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	today := svc.businessToday()
	if err := svc.repo.UpsertFxRates(ctx, []domain.LedgerFxRate{{
		Quote: domain.LedgerCurrencyUSD, RateDate: today, RateMicros: 6_500_000,
		Source: "test", FetchedAt: svc.nowUTC(),
	}}); err != nil {
		t.Fatalf("seed fx: %v", err)
	}
	conv, err := svc.loadFxConverter(ctx, svc.repo, []string{domain.LedgerCurrencyUSD})
	if err != nil {
		t.Fatalf("load converter: %v", err)
	}
	if conv.rateDate != today {
		t.Fatalf("rate date = %q", conv.rateDate)
	}
	// 使用库中汇率而不是 mock 默认值 7.0。
	if got, err := conv.convertCents(100, domain.LedgerCurrencyUSD); err != nil || got != 650 {
		t.Fatalf("convert = %d, %v", got, err)
	}
	_ = owner
}
