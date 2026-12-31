package service

import (
	"strings"
	"testing"
	"time"

	"peak/libs/domain"
	bizerr "peak/libs/errors"
)

func seedQuote(t *testing.T, svc *Service, symbol, date string, price int64) {
	t.Helper()
	if err := svc.repo.UpsertQuotes(t.Context(), []domain.MarketQuote{{
		Symbol: symbol, TradeDate: date, PriceScaled: price, Source: "tencent", FetchedAt: time.Now(),
	}}); err != nil {
		t.Fatalf("seed quote: %v", err)
	}
}

func TestDividendReinvestmentResolvesNAV(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "110011"}); err != nil {
		t.Fatalf("asset: %v", err)
	}
	seedQuote(t, svc, "110011", "2026-01-06", 12_500)

	view, err := svc.CreateDividendReinvestment(ctx, owner, "t", DividendReinvestmentInput{
		Symbol: "110011", AdjustDate: "2026-01-06", SharesScaled: 800_000, Note: "红利再投资",
	})
	if err != nil {
		t.Fatalf("reinvest: %v", err)
	}
	if view.PriceScaled != 12_500 || view.PriceDate != "2026-01-06" || view.AmountCents != 10_000 {
		t.Fatalf("view = %+v", view)
	}
	if view.Adjustment.Kind != domain.LedgerCashDividend || view.Adjustment.AmountCents != 10_000 ||
		view.Adjustment.Symbol != "110011" || view.Adjustment.Note != "红利再投资" {
		t.Fatalf("adjustment = %+v", view.Adjustment)
	}
	if view.Trade.Direction != domain.LedgerTradeBuy || view.Trade.Status != domain.LedgerTradeConfirmed ||
		view.Trade.SharesScaled != 800_000 || view.Trade.PriceScaled != 12_500 ||
		view.Trade.AmountCents != 10_000 || view.Trade.FeeCents != 0 || view.Trade.Name != "易方达优质精选" {
		t.Fatalf("trade = %+v", view.Trade)
	}
	adjusts, err := svc.ListCashAdjustments(ctx, owner)
	if err != nil || len(adjusts) != 1 || adjusts[0].ID != view.Adjustment.ID {
		t.Fatalf("adjustments = %+v, %v", adjusts, err)
	}
	trades, err := svc.ListTrades(ctx, owner)
	if err != nil || len(trades) != 1 || trades[0].ID != view.Trade.ID {
		t.Fatalf("trades = %+v, %v", trades, err)
	}
}

func TestDividendReinvestmentFallsBackToEarlierNAV(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "110011"}); err != nil {
		t.Fatalf("asset: %v", err)
	}
	seedQuote(t, svc, "110011", "2026-01-05", 15_000)
	// 确认日无行情且来源不再补数：回退到不晚于确认日的最近一条净值。
	svc.SetQuoteProvider(fixedProvider{name: "custom"})

	view, err := svc.CreateDividendReinvestment(ctx, owner, "t", DividendReinvestmentInput{
		Symbol: "110011", AdjustDate: "2026-01-06", SharesScaled: 100_000,
	})
	if err != nil {
		t.Fatalf("reinvest fallback: %v", err)
	}
	if view.PriceScaled != 15_000 || view.PriceDate != "2026-01-05" || view.AmountCents != 1_500 {
		t.Fatalf("view = %+v", view)
	}
}

func TestDividendReinvestmentManualPriceAndErrors(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "110011"}); err != nil {
		t.Fatalf("asset: %v", err)
	}
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"}); err != nil {
		t.Fatalf("stock: %v", err)
	}
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "CASH"}); err != nil {
		t.Fatalf("cash: %v", err)
	}
	archived := true
	stock, _ := svc.ListAssets(ctx, owner)
	var stockID uint64
	for _, item := range stock {
		if item.Symbol == "600519" {
			stockID = item.ID
		}
	}
	if _, err := svc.UpdateAsset(ctx, owner, "t", stockID, AssetPatchInput{Archived: &archived}); err != nil {
		t.Fatalf("archive: %v", err)
	}

	// 手动指定净值时无需行情。
	svc.SetQuoteProvider(fixedProvider{name: "custom"})
	view, err := svc.CreateDividendReinvestment(ctx, owner, "t", DividendReinvestmentInput{
		Symbol: "110011", AdjustDate: "2026-01-06", SharesScaled: 100_000, PriceScaled: 20_000,
	})
	if err != nil || view.PriceScaled != 20_000 || view.PriceDate != "2026-01-06" || view.AmountCents != 2_000 {
		t.Fatalf("manual price = %+v, %v", view, err)
	}

	cases := []struct {
		name string
		in   DividendReinvestmentInput
	}{
		{"missing symbol", DividendReinvestmentInput{AdjustDate: "2026-01-06", SharesScaled: 100_000}},
		{"unknown symbol", DividendReinvestmentInput{Symbol: "999999", AdjustDate: "2026-01-06", SharesScaled: 100_000}},
		{"archived asset", DividendReinvestmentInput{Symbol: "600519", AdjustDate: "2026-01-06", SharesScaled: 100_000, PriceScaled: 20_000}},
		{"cash asset", DividendReinvestmentInput{Symbol: "CASH", AdjustDate: "2026-01-06", SharesScaled: 100_000, PriceScaled: 20_000}},
		{"zero shares", DividendReinvestmentInput{Symbol: "110011", AdjustDate: "2026-01-06", SharesScaled: 0, PriceScaled: 20_000}},
		{"bad precision", DividendReinvestmentInput{Symbol: "110011", AdjustDate: "2026-01-06", SharesScaled: 1_234_567, PriceScaled: 20_000}},
		{"future date", DividendReinvestmentInput{Symbol: "110011", AdjustDate: "2999-01-01", SharesScaled: 100_000, PriceScaled: 20_000}},
		{"bad date", DividendReinvestmentInput{Symbol: "110011", AdjustDate: "2026/01/06", SharesScaled: 100_000, PriceScaled: 20_000}},
		{"long note", DividendReinvestmentInput{Symbol: "110011", AdjustDate: "2026-01-06", SharesScaled: 100_000, PriceScaled: 20_000, Note: strings.Repeat("好", MaxReturnNoteLen+1)}},
		{"identifier note", DividendReinvestmentInput{Symbol: "110011", AdjustDate: "2026-01-06", SharesScaled: 100_000, PriceScaled: 20_000, Note: "身份证 110101199003072316"}},
		{"price too large", DividendReinvestmentInput{Symbol: "110011", AdjustDate: "2026-01-06", SharesScaled: 100_000, PriceScaled: MaxPriceScaled + 1}},
	}
	for _, tc := range cases {
		if _, err := svc.CreateDividendReinvestment(ctx, owner, "t", tc.in); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("%s err = %v", tc.name, err)
		}
	}

	// 无行情且未手动填净值时给出明确提示。
	if _, err := svc.CreateDividendReinvestment(ctx, owner, "t", DividendReinvestmentInput{
		Symbol: "110011", AdjustDate: "2026-01-06", SharesScaled: 100_000,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument || !strings.Contains(err.Error(), "请手动填写净值") {
		t.Fatalf("missing nav err = %v", err)
	}

	// 交易记录数量达到上限时拒绝。
	svc.opts.MaxReturnRecords = 1
	if _, err := svc.CreateDividendReinvestment(ctx, owner, "t", DividendReinvestmentInput{
		Symbol: "110011", AdjustDate: "2026-01-07", SharesScaled: 100_000, PriceScaled: 20_000,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("limit err = %v", err)
	}
}
