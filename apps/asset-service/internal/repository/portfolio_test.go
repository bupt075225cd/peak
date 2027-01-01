package repository

import (
	"context"
	"testing"
	"time"

	"peak/libs/domain"
)

func sampleAsset(owner, symbol string) *domain.LedgerPortfolioAsset {
	now := time.Now().UTC().Truncate(time.Second)
	return &domain.LedgerPortfolioAsset{
		OwnerRef: owner, RowUID: "asset-" + symbol, Symbol: symbol,
		AliasCipher: []byte("alias"), Kind: domain.LedgerAssetStock,
		Market: domain.LedgerMarketSH, Currency: "CNY",
		KeyVersion: 1, RowMAC: []byte("mac"),
		CreatedAt: now, UpdatedAt: now,
	}
}

func sampleTrade(owner, symbol string) *domain.LedgerTrade {
	now := time.Now().UTC().Truncate(time.Second)
	return &domain.LedgerTrade{
		OwnerRef: owner, RowUID: "trade-" + symbol, Symbol: symbol,
		TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy, Status: domain.LedgerTradeConfirmed,
		SharesCipher: []byte("shares"), PriceCipher: []byte("price"),
		FeeCipher: []byte("fee"), AmountCipher: []byte("amount"), NoteCipher: []byte("note"),
		KeyVersion: 1, RowMAC: []byte("mac"),
		CreatedAt: now, UpdatedAt: now,
	}
}

func TestSymbolDictionaryAndQuotes(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	// 空写入是幂等无害的。
	if err := r.UpsertSymbols(ctx, nil); err != nil {
		t.Fatalf("upsert empty symbols: %v", err)
	}
	if err := r.UpsertQuotes(ctx, nil); err != nil {
		t.Fatalf("upsert empty quotes: %v", err)
	}

	rows := []domain.MarketSymbol{
		{Symbol: "600519", Name: "贵州茅台", Kind: domain.LedgerAssetStock, Market: domain.LedgerMarketSH, Currency: "CNY"},
		{Symbol: "110011", Name: "易方达中小盘", Kind: domain.LedgerAssetFundOTC, Market: domain.LedgerMarketOTC, Currency: "CNY"},
	}
	if err := r.UpsertSymbols(ctx, rows); err != nil {
		t.Fatalf("upsert symbols: %v", err)
	}

	// 同代码重复写入按代码更新名称。
	if err := r.UpsertSymbols(ctx, []domain.MarketSymbol{
		{Symbol: "600519", Name: "贵州茅台酒", Kind: domain.LedgerAssetStock, Market: domain.LedgerMarketSH, Currency: "CNY"},
	}); err != nil {
		t.Fatalf("upsert conflict: %v", err)
	}
	got, err := r.GetSymbol(ctx, "600519")
	if err != nil || got == nil || got.Name != "贵州茅台酒" {
		t.Fatalf("get symbol = %+v, %v", got, err)
	}
	if missing, err := r.GetSymbol(ctx, "000001"); err != nil || missing != nil {
		t.Fatalf("missing symbol = %+v, %v", missing, err)
	}

	// 模糊搜索命中代码或名称；limit 越界回落到默认值。
	if hits, err := r.SearchSymbols(ctx, "茅台", 0); err != nil || len(hits) != 1 {
		t.Fatalf("search by name = %+v, %v", hits, err)
	}
	if hits, err := r.SearchSymbols(ctx, "110", 100); err != nil || len(hits) != 1 {
		t.Fatalf("search by code = %+v, %v", hits, err)
	}
	if hits, err := r.SearchSymbols(ctx, "  ", 5); err != nil || len(hits) != 2 {
		t.Fatalf("search blank = %+v, %v", hits, err)
	}

	if empty, err := r.ListSymbols(ctx, nil); err != nil || empty != nil {
		t.Fatalf("list empty symbols = %+v, %v", empty, err)
	}
	if list, err := r.ListSymbols(ctx, []string{"600519", "110011"}); err != nil || len(list) != 2 {
		t.Fatalf("list symbols = %+v, %v", list, err)
	}

	// 行情写入幂等，区间查询按日期过滤。
	quotes := []domain.MarketQuote{
		{Symbol: "600519", TradeDate: "2026-01-05", PriceScaled: 1_500_000, Source: "mock", FetchedAt: time.Now()},
		{Symbol: "600519", TradeDate: "2026-01-06", PriceScaled: 1_510_000, Source: "mock", FetchedAt: time.Now()},
		{Symbol: "110011", TradeDate: "2026-01-06", PriceScaled: 100_000, Source: "mock", FetchedAt: time.Now()},
	}
	if err := r.UpsertQuotes(ctx, quotes); err != nil {
		t.Fatalf("upsert quotes: %v", err)
	}
	if err := r.UpsertQuotes(ctx, []domain.MarketQuote{
		{Symbol: "600519", TradeDate: "2026-01-06", PriceScaled: 1_520_000, Source: "mock2", FetchedAt: time.Now()},
	}); err != nil {
		t.Fatalf("upsert quote conflict: %v", err)
	}

	if none, err := r.ListQuotes(ctx, nil, "2026-01-01", "2026-01-31"); err != nil || none != nil {
		t.Fatalf("list empty quotes = %+v, %v", none, err)
	}
	list, err := r.ListQuotes(ctx, []string{"600519"}, "2026-01-01", "2026-01-31")
	if err != nil || len(list) != 2 || list[1].PriceScaled != 1_520_000 {
		t.Fatalf("list quotes = %+v, %v", list, err)
	}
	if limited, err := r.ListQuotes(ctx, []string{"600519"}, "2026-01-06", "2026-01-06"); err != nil || len(limited) != 1 {
		t.Fatalf("list quotes range = %+v, %v", limited, err)
	}

	if latest, err := r.LatestQuoteDate(ctx, nil); err != nil || latest != "" {
		t.Fatalf("latest empty = %q, %v", latest, err)
	}
	if latest, err := r.LatestQuoteDate(ctx, []string{"600519", "110011"}); err != nil || latest != "2026-01-06" {
		t.Fatalf("latest = %q, %v", latest, err)
	}
	if latest, err := r.LatestQuoteDate(ctx, []string{"000001"}); err != nil || latest != "" {
		t.Fatalf("latest missing = %q, %v", latest, err)
	}

	if n, err := r.QuoteCoverage(ctx, nil, "2026-01-01", "2026-01-31"); err != nil || n != 0 {
		t.Fatalf("coverage empty = %d, %v", n, err)
	}
	if n, err := r.QuoteCoverage(ctx, []string{"600519", "110011"}, "2026-01-01", "2026-01-31"); err != nil || n != 3 {
		t.Fatalf("coverage = %d, %v", n, err)
	}

	if err := r.DeleteQuotesBefore(ctx, "2026-01-06"); err != nil {
		t.Fatalf("delete quotes before: %v", err)
	}
	if n, _ := r.QuoteCoverage(ctx, []string{"600519", "110011"}, "2026-01-01", "2026-01-31"); n != 2 {
		t.Fatalf("coverage after cleanup = %d", n)
	}
}

func TestPortfolioAssetRepository(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	asset := sampleAsset("owner-a", "600519")
	if err := r.CreateAsset(ctx, asset); err != nil {
		t.Fatalf("create asset: %v", err)
	}
	if asset.ID == 0 {
		t.Fatal("asset id not assigned")
	}

	got, err := r.GetAsset(ctx, "owner-a", asset.ID)
	if err != nil || got == nil || got.Symbol != "600519" {
		t.Fatalf("get asset = %+v, %v", got, err)
	}
	if other, _ := r.GetAsset(ctx, "owner-b", asset.ID); other != nil {
		t.Fatal("cross-owner get must be nil")
	}
	if missing, _ := r.GetAsset(ctx, "owner-a", asset.ID+999); missing != nil {
		t.Fatal("missing asset must be nil")
	}

	bySymbol, err := r.GetAssetBySymbol(ctx, "owner-a", "600519")
	if err != nil || bySymbol == nil || bySymbol.ID != asset.ID {
		t.Fatalf("get asset by symbol = %+v, %v", bySymbol, err)
	}
	if none, _ := r.GetAssetBySymbol(ctx, "owner-a", "000001"); none != nil {
		t.Fatal("missing symbol asset must be nil")
	}

	// 归档后默认列表隐藏，includeArchived 时仍可见；类别变更同样落库。
	asset.Archived = true
	asset.Kind = domain.LedgerAssetFundOTC
	asset.AliasCipher = []byte("new-alias")
	asset.RowUID = "asset-row-2"
	asset.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	if err := r.UpdateAsset(ctx, asset); err != nil {
		t.Fatalf("update asset: %v", err)
	}
	updated, _ := r.GetAsset(ctx, "owner-a", asset.ID)
	if updated == nil || !updated.Archived || updated.Kind != domain.LedgerAssetFundOTC ||
		string(updated.AliasCipher) != "new-alias" || updated.RowUID != "asset-row-2" {
		t.Fatalf("updated asset = %+v", updated)
	}
	if list, err := r.ListAssets(ctx, "owner-a", false); err != nil || len(list) != 0 {
		t.Fatalf("active assets = %+v, %v", list, err)
	}
	if list, err := r.ListAssets(ctx, "owner-a", true); err != nil || len(list) != 1 {
		t.Fatalf("all assets = %+v, %v", list, err)
	}

	if n, err := r.CountAssets(ctx, "owner-a"); err != nil || n != 1 {
		t.Fatalf("count assets = %d, %v", n, err)
	}
	if n, _ := r.CountAssets(ctx, "owner-b"); n != 0 {
		t.Fatalf("count other owner assets = %d", n)
	}

	// 全站跟踪标的去重且排除归档。
	active := sampleAsset("owner-b", "110011")
	if err := r.CreateAsset(ctx, active); err != nil {
		t.Fatalf("create active asset: %v", err)
	}
	duplicate := sampleAsset("owner-c", "110011")
	if err := r.CreateAsset(ctx, duplicate); err != nil {
		t.Fatalf("create duplicate asset: %v", err)
	}
	// 现金类资产不需要行情，不应出现在跟踪列表。
	cash := sampleAsset("owner-b", "CASH-X")
	cash.Kind = domain.LedgerAssetCash
	if err := r.CreateAsset(ctx, cash); err != nil {
		t.Fatalf("create cash asset: %v", err)
	}
	symbols, err := r.ListPortfolioSymbols(ctx)
	if err != nil || len(symbols) != 1 || symbols[0] != "110011" {
		t.Fatalf("portfolio symbols = %+v, %v", symbols, err)
	}
}

func TestPortfolioTradeRepository(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	early := sampleTrade("owner-a", "600519")
	early.TradeDate = "2026-01-05"
	late := sampleTrade("owner-a", "110011")
	late.TradeDate = "2026-02-05"
	for _, row := range []*domain.LedgerTrade{late, early} {
		if err := r.CreateTrade(ctx, row); err != nil {
			t.Fatalf("create trade: %v", err)
		}
	}

	// 按业务日升序返回，且不包含其他主体的记录。
	other := sampleTrade("owner-b", "600519")
	if err := r.CreateTrade(ctx, other); err != nil {
		t.Fatalf("create other trade: %v", err)
	}
	list, err := r.ListTrades(ctx, "owner-a")
	if err != nil || len(list) != 2 || list[0].Symbol != "600519" || list[1].Symbol != "110011" {
		t.Fatalf("list trades = %+v, %v", list, err)
	}

	got, err := r.GetTrade(ctx, "owner-a", early.ID)
	if err != nil || got == nil || got.Symbol != "600519" {
		t.Fatalf("get trade = %+v, %v", got, err)
	}
	if none, _ := r.GetTrade(ctx, "owner-b", early.ID); none != nil {
		t.Fatal("cross-owner trade must be nil")
	}

	// 回填净值确认后状态、密文与成员快照都要落库（换行标识后所有密文随之重封）。
	early.Status = domain.LedgerTradePendingNAV
	early.SharesCipher = []byte("shares-2")
	early.PriceCipher = []byte("nav")
	early.FeeCipher = []byte("fee-2")
	early.AmountCipher = []byte("amount-2")
	early.NoteCipher = []byte("note-2")
	early.MemberCipher = []byte("member-2")
	early.RowUID = "trade-row-2"
	early.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	if err := r.UpdateTrade(ctx, early); err != nil {
		t.Fatalf("update trade: %v", err)
	}
	updated, _ := r.GetTrade(ctx, "owner-a", early.ID)
	if updated == nil || updated.Status != domain.LedgerTradePendingNAV ||
		string(updated.PriceCipher) != "nav" || updated.RowUID != "trade-row-2" {
		t.Fatalf("updated trade = %+v", updated)
	}
	if string(updated.SharesCipher) != "shares-2" || string(updated.FeeCipher) != "fee-2" ||
		string(updated.NoteCipher) != "note-2" || string(updated.MemberCipher) != "member-2" {
		t.Fatalf("re-sealed ciphers must persist: %+v", updated)
	}

	if n, err := r.CountTrades(ctx, "owner-a"); err != nil || n != 2 {
		t.Fatalf("count trades = %d, %v", n, err)
	}

	if err := r.DeleteTrade(ctx, "owner-a", early.ID); err != nil {
		t.Fatalf("delete trade: %v", err)
	}
	if deleted, _ := r.GetTrade(ctx, "owner-a", early.ID); deleted != nil {
		t.Fatal("soft deleted trade must be nil")
	}
	if n, _ := r.CountTrades(ctx, "owner-a"); n != 1 {
		t.Fatalf("count after delete = %d", n)
	}
	if n, _ := r.CountTrades(ctx, "owner-b"); n != 1 {
		t.Fatalf("other owner count = %d", n)
	}
}

func TestCashAccountAndAdjustmentRepository(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	if got, err := r.GetCashAccount(ctx, "owner-a", "CNY"); err != nil || got != nil {
		t.Fatalf("missing cash account = %+v, %v", got, err)
	}

	account := &domain.LedgerCashAccount{
		OwnerRef: "owner-a", RowUID: "cash-row-1", Currency: "CNY",
		OpeningDate: "2026-01-01", OpeningCipher: []byte("opening-1"),
		KeyVersion: 1, RowMAC: []byte("mac"),
	}
	if err := r.UpsertCashAccount(ctx, account); err != nil {
		t.Fatalf("upsert cash account: %v", err)
	}
	got, err := r.GetCashAccount(ctx, "owner-a", "CNY")
	if err != nil || got == nil || string(got.OpeningCipher) != "opening-1" {
		t.Fatalf("cash account = %+v, %v", got, err)
	}

	// 同主人同币种再次写入应覆盖而不是新增。
	account.RowUID = "cash-row-2"
	account.OpeningDate = "2026-02-01"
	account.OpeningCipher = []byte("opening-2")
	if err := r.UpsertCashAccount(ctx, account); err != nil {
		t.Fatalf("upsert cash account again: %v", err)
	}
	if got, _ = r.GetCashAccount(ctx, "owner-a", "CNY"); got == nil || got.RowUID != "cash-row-2" || got.OpeningDate != "2026-02-01" {
		t.Fatalf("overwritten cash account = %+v", got)
	}
	// 其他币种互不影响。
	if other, _ := r.GetCashAccount(ctx, "owner-a", "USD"); other != nil {
		t.Fatal("unexpected USD account")
	}

	adjustments := []*domain.LedgerCashAdjustment{
		{
			OwnerRef: "owner-a", RowUID: "adj-2", Symbol: "600519", Kind: domain.LedgerCashDividend,
			AdjustDate: "2026-03-01", AmountCipher: []byte("a2"), NoteCipher: []byte("n2"),
			KeyVersion: 1, RowMAC: []byte("mac"),
		},
		{
			OwnerRef: "owner-a", RowUID: "adj-1", Symbol: "600519", Kind: domain.LedgerCashFee,
			AdjustDate: "2026-01-10", AmountCipher: []byte("a1"), NoteCipher: []byte("n1"),
			KeyVersion: 1, RowMAC: []byte("mac"),
		},
	}
	for _, row := range adjustments {
		if err := r.CreateCashAdjustment(ctx, row); err != nil {
			t.Fatalf("create adjustment: %v", err)
		}
	}
	if err := r.CreateCashAdjustment(ctx, &domain.LedgerCashAdjustment{
		OwnerRef: "owner-b", RowUID: "adj-other", Kind: domain.LedgerCashOther,
		AdjustDate: "2026-01-01", AmountCipher: []byte("x"), NoteCipher: []byte("x"),
		KeyVersion: 1, RowMAC: []byte("mac"),
	}); err != nil {
		t.Fatalf("create other adjustment: %v", err)
	}

	list, err := r.ListCashAdjustments(ctx, "owner-a")
	if err != nil || len(list) != 2 || list[0].RowUID != "adj-1" || list[1].RowUID != "adj-2" {
		t.Fatalf("list adjustments = %+v, %v", list, err)
	}

	if err := r.DeleteCashAdjustment(ctx, "owner-a", adjustments[0].ID); err != nil {
		t.Fatalf("delete adjustment: %v", err)
	}
	if list, _ = r.ListCashAdjustments(ctx, "owner-a"); len(list) != 1 || list[0].RowUID != "adj-1" {
		t.Fatalf("adjustments after delete = %+v", list)
	}
}

func TestShareAdjustmentRepository(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	rows := []*domain.LedgerShareAdjustment{
		{
			OwnerRef: "owner-a", RowUID: "share-2", Symbol: "510300",
			Kind: domain.LedgerShareAdjustMerge, AdjustDate: "2026-03-01",
			RatioFromCipher: []byte("f2"), RatioToCipher: []byte("t2"),
			NoteCipher: []byte("n2"), KeyVersion: 1, RowMAC: []byte("mac"),
		},
		{
			OwnerRef: "owner-a", RowUID: "share-1", Symbol: "510300",
			Kind: domain.LedgerShareAdjustSplit, AdjustDate: "2026-01-10",
			RatioFromCipher: []byte("f1"), RatioToCipher: []byte("t1"),
			NoteCipher: []byte("n1"), KeyVersion: 1, RowMAC: []byte("mac"),
		},
	}
	for _, row := range rows {
		if err := r.CreateShareAdjustment(ctx, row); err != nil {
			t.Fatalf("create share adjustment: %v", err)
		}
	}
	if err := r.CreateShareAdjustment(ctx, &domain.LedgerShareAdjustment{
		OwnerRef: "owner-b", RowUID: "share-other", Symbol: "510300",
		Kind: domain.LedgerShareAdjustSplit, AdjustDate: "2026-01-01",
		RatioFromCipher: []byte("x"), RatioToCipher: []byte("x"), NoteCipher: []byte("x"),
		KeyVersion: 1, RowMAC: []byte("mac"),
	}); err != nil {
		t.Fatalf("create other share adjustment: %v", err)
	}

	list, err := r.ListShareAdjustments(ctx, "owner-a")
	if err != nil || len(list) != 2 || list[0].RowUID != "share-1" || list[1].RowUID != "share-2" {
		t.Fatalf("list share adjustments = %+v, %v", list, err)
	}
	if err := r.DeleteShareAdjustment(ctx, "owner-a", rows[0].ID); err != nil {
		t.Fatalf("delete share adjustment: %v", err)
	}
	if list, _ = r.ListShareAdjustments(ctx, "owner-a"); len(list) != 1 || list[0].RowUID != "share-1" {
		t.Fatalf("share adjustments after delete = %+v", list)
	}
	// 跨主人删除不影响他人数据。
	if err := r.DeleteShareAdjustment(ctx, "owner-b", rows[1].ID); err != nil {
		t.Fatalf("cross-owner delete: %v", err)
	}
	if list, _ = r.ListShareAdjustments(ctx, "owner-a"); len(list) != 1 || list[0].RowUID != "share-1" {
		t.Fatalf("cross-owner delete changed owner-a = %+v", list)
	}
}
