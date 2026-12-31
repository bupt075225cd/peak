package domain

import "testing"

func TestLedgerMarketEnums(t *testing.T) {
	kinds := []string{
		LedgerAssetStock, LedgerAssetETF, LedgerAssetFundOTC, LedgerAssetBond, LedgerAssetCash,
	}
	labels := map[string]string{
		LedgerAssetStock:   "股票",
		LedgerAssetETF:     "场内基金",
		LedgerAssetFundOTC: "场外基金",
		LedgerAssetBond:    "债券",
		LedgerAssetCash:    "现金",
	}
	for _, kind := range kinds {
		if !LedgerAssetKindValid(kind) {
			t.Fatalf("kind %q should be valid", kind)
		}
		if got := LedgerAssetKindLabel(kind); got != labels[kind] {
			t.Fatalf("label %q = %q, want %q", kind, got, labels[kind])
		}
	}
	if LedgerAssetKindValid("crypto") || LedgerAssetKindValid("") {
		t.Fatal("unknown kind should be invalid")
	}
	if got := LedgerAssetKindLabel("crypto"); got != "crypto" {
		t.Fatalf("unknown label = %q", got)
	}

	// 只有现金类不需要行情。
	for _, kind := range kinds {
		want := kind != LedgerAssetCash
		if got := LedgerAssetNeedsQuote(kind); got != want {
			t.Fatalf("needs quote %q = %v, want %v", kind, got, want)
		}
	}

	if !LedgerTradeDirectionValid(LedgerTradeBuy) || !LedgerTradeDirectionValid(LedgerTradeSell) {
		t.Fatal("buy/sell should be valid directions")
	}
	if LedgerTradeDirectionValid("move") || LedgerTradeDirectionValid("") {
		t.Fatal("unknown direction should be invalid")
	}

	for _, kind := range []string{
		LedgerCashDividend, LedgerCashCoupon, LedgerCashFee, LedgerCashTax, LedgerCashOther,
	} {
		if !LedgerCashAdjustKindValid(kind) {
			t.Fatalf("cash adjust kind %q should be valid", kind)
		}
	}
	if LedgerCashAdjustKindValid("bonus") || LedgerCashAdjustKindValid("") {
		t.Fatal("unknown cash adjust kind should be invalid")
	}
	for _, kind := range []string{LedgerShareAdjustMerge, LedgerShareAdjustSplit} {
		if !LedgerShareAdjustKindValid(kind) {
			t.Fatalf("share adjust kind %q should be valid", kind)
		}
	}
	if LedgerShareAdjustKindValid("convert") || LedgerShareAdjustKindValid("") {
		t.Fatal("unknown share adjust kind should be invalid")
	}

	for _, reason := range []string{
		LedgerAdjustMissingQuote, LedgerAdjustPendingNAV, LedgerAdjustSpecialAsset, LedgerAdjustOtherReason,
	} {
		if !LedgerAdjustReasonValid(reason) {
			t.Fatalf("adjust reason %q should be valid", reason)
		}
	}
	if LedgerAdjustReasonValid("guess") || LedgerAdjustReasonValid("") {
		t.Fatal("unknown adjust reason should be invalid")
	}
}
