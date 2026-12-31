package service

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"peak/libs/domain"
	bizerr "peak/libs/errors"
)

func engineTrade(symbol, date, direction string, sharesScaled, priceScaled int64) TradeView {
	return TradeView{
		Symbol: symbol, TradeDate: date, Direction: direction,
		Status: domain.LedgerTradeConfirmed, SharesScaled: sharesScaled,
		PriceScaled: priceScaled, AmountCents: tradeAmountCents(sharesScaled, priceScaled),
	}
}

func TestShareAdjustmentMergeKeepsValue(t *testing.T) {
	data := portfolioData{
		assets: []AssetView{{ID: 1, Symbol: "510300", Alias: "沪深300ETF", Kind: domain.LedgerAssetETF}},
		trades: []TradeView{engineTrade("510300", "2026-01-05", domain.LedgerTradeBuy, 10_000_000, 10_000)},
		shareAdjusts: []ShareAdjustmentView{{
			Symbol: "510300", Kind: domain.LedgerShareAdjustMerge,
			AdjustDate: "2026-01-06", RatioFrom: 2, RatioTo: 1,
		}},
		opening: CashAccountView{OpeningDate: "2026-01-02", OpeningCents: 100_000},
	}
	quotes := map[string][]quotePoint{"510300": {
		{date: "2026-01-05", price: 10_000},
		{date: "2026-01-06", price: 20_000},
		{date: "2026-01-07", price: 22_000},
	}}
	res := computePortfolio(data, quotes, []string{"2026-01-05", "2026-01-06", "2026-01-07"})

	if len(res.points) != 3 || res.points[1].ValueCents != 100_000 {
		t.Fatalf("merge day value not continuous: %+v", res.points)
	}
	if res.points[2].ValueCents != 110_000 || res.twr == nil || math.Abs(*res.twr-0.1) > 1e-9 {
		t.Fatalf("post-merge value/twr = %+v / %v", res.points[2], res.twr)
	}
	if len(res.positions) != 1 {
		t.Fatalf("positions = %+v", res.positions)
	}
	pos := res.positions[0]
	if pos.SharesScaled != 5_000_000 || pos.CostCents != 100_000 ||
		pos.PriceScaled != 22_000 || pos.ValueCents != 110_000 || pos.PnLCents != 10_000 {
		t.Fatalf("post-merge position = %+v", pos)
	}
}

func TestShareAdjustmentSplitKeepsValue(t *testing.T) {
	data := portfolioData{
		assets: []AssetView{{ID: 1, Symbol: "510300", Alias: "沪深300ETF", Kind: domain.LedgerAssetETF}},
		trades: []TradeView{engineTrade("510300", "2026-01-05", domain.LedgerTradeBuy, 10_000_000, 10_000)},
		shareAdjusts: []ShareAdjustmentView{{
			Symbol: "510300", Kind: domain.LedgerShareAdjustSplit,
			AdjustDate: "2026-01-06", RatioFrom: 1, RatioTo: 2,
		}},
		opening: CashAccountView{OpeningDate: "2026-01-02", OpeningCents: 100_000},
	}
	quotes := map[string][]quotePoint{"510300": {
		{date: "2026-01-05", price: 10_000},
		{date: "2026-01-06", price: 5_000},
		{date: "2026-01-07", price: 5_500},
	}}
	res := computePortfolio(data, quotes, []string{"2026-01-05", "2026-01-06", "2026-01-07"})

	if len(res.points) != 3 || res.points[1].ValueCents != 100_000 || res.points[2].ValueCents != 110_000 {
		t.Fatalf("split values = %+v", res.points)
	}
	if res.twr == nil || math.Abs(*res.twr-0.1) > 1e-9 {
		t.Fatalf("split twr = %v", res.twr)
	}
	pos := res.positions[0]
	if pos.SharesScaled != 20_000_000 || pos.CostCents != 100_000 || pos.ValueCents != 110_000 {
		t.Fatalf("post-split position = %+v", pos)
	}
}

func TestShareAdjustmentMissingQuoteUsesScaledFallback(t *testing.T) {
	data := portfolioData{
		assets: []AssetView{{ID: 1, Symbol: "510300", Alias: "沪深300ETF", Kind: domain.LedgerAssetETF}},
		trades: []TradeView{engineTrade("510300", "2026-01-05", domain.LedgerTradeBuy, 10_000_000, 10_000)},
		shareAdjusts: []ShareAdjustmentView{{
			Symbol: "510300", Kind: domain.LedgerShareAdjustMerge,
			AdjustDate: "2026-01-06", RatioFrom: 2, RatioTo: 1,
		}},
		opening: CashAccountView{OpeningDate: "2026-01-02", OpeningCents: 100_000},
	}
	// 除权日及次日无行情：回退价格按比例换算，不应出现市值腰斩或翻倍。
	quotes := map[string][]quotePoint{"510300": {
		{date: "2026-01-05", price: 10_000},
		{date: "2026-01-08", price: 22_000},
	}}
	dates := []string{"2026-01-05", "2026-01-06", "2026-01-07", "2026-01-08"}
	res := computePortfolio(data, quotes, dates)

	for i, want := range []int64{100_000, 100_000, 100_000, 110_000} {
		if res.points[i].ValueCents != want {
			t.Fatalf("point %d = %+v, want %d", i, res.points[i], want)
		}
	}
	if res.positions[0].PriceScaled != 22_000 || res.positions[0].PriceDate != "2026-01-08" {
		t.Fatalf("position price = %+v", res.positions[0])
	}
}

func TestShareAdjustmentScalesMemberShares(t *testing.T) {
	firstID, secondID := uint64(1), uint64(2)
	first := engineTrade("510300", "2026-01-05", domain.LedgerTradeBuy, 10_000, 10_000)
	first.MemberID, first.MemberName = &firstID, "甲"
	second := engineTrade("510300", "2026-01-05", domain.LedgerTradeBuy, 10_000, 10_000)
	second.MemberID, second.MemberName = &secondID, "乙"
	data := portfolioData{
		assets:       []AssetView{{ID: 1, Symbol: "510300", Alias: "沪深300ETF", Kind: domain.LedgerAssetETF}},
		trades:       []TradeView{first, second},
		shareAdjusts: []ShareAdjustmentView{{Symbol: "510300", Kind: domain.LedgerShareAdjustMerge, AdjustDate: "2026-01-06", RatioFrom: 3, RatioTo: 2}},
		opening:      CashAccountView{OpeningDate: "2026-01-02", OpeningCents: 200},
	}
	quotes := map[string][]quotePoint{"510300": {
		{date: "2026-01-05", price: 10_000},
		{date: "2026-01-06", price: 15_000},
	}}
	res := computePortfolio(data, quotes, []string{"2026-01-05", "2026-01-06"})

	if len(res.positions) != 2 {
		t.Fatalf("positions = %+v", res.positions)
	}
	byName := map[string]ReturnsPosition{}
	var totalShares, totalCost int64
	for _, pos := range res.positions {
		byName[pos.MemberName] = pos
		totalShares += pos.SharesScaled
		totalCost += pos.CostCents
	}
	if totalShares != 13_333 || totalCost != 200 {
		// 2 份按 2/3 折算为 1.3333 份，各成员份额合计须与聚合持仓一致。
		t.Fatalf("member totals = shares %d cost %d", totalShares, totalCost)
	}
	if byName["甲"].SharesScaled+byName["乙"].SharesScaled != totalShares || byName["甲"].SharesScaled == 0 || byName["乙"].SharesScaled == 0 {
		t.Fatalf("member shares = %+v", byName)
	}
	if res.points[0].ValueCents != 200 || res.points[1].ValueCents != 200 {
		t.Fatalf("member scenario values = %+v", res.points)
	}
}

func TestShareAdjustmentAppliesBeforeSameDayTrade(t *testing.T) {
	data := portfolioData{
		assets: []AssetView{{ID: 1, Symbol: "510300", Alias: "沪深300ETF", Kind: domain.LedgerAssetETF}},
		trades: []TradeView{
			engineTrade("510300", "2026-01-05", domain.LedgerTradeBuy, 10_000_000, 10_000),
			engineTrade("510300", "2026-01-06", domain.LedgerTradeSell, 5_000_000, 20_000),
		},
		shareAdjusts: []ShareAdjustmentView{{
			Symbol: "510300", Kind: domain.LedgerShareAdjustMerge,
			AdjustDate: "2026-01-06", RatioFrom: 2, RatioTo: 1,
		}},
		opening: CashAccountView{OpeningDate: "2026-01-02", OpeningCents: 100_000},
	}
	quotes := map[string][]quotePoint{"510300": {
		{date: "2026-01-05", price: 10_000},
		{date: "2026-01-06", price: 20_000},
	}}
	res := computePortfolio(data, quotes, []string{"2026-01-05", "2026-01-06"})

	if res.cashCents != 100_000 || len(res.positions) != 0 {
		t.Fatalf("same-day sell after merge = cash %d positions %+v", res.cashCents, res.positions)
	}
	if res.points[1].ValueCents != 100_000 {
		t.Fatalf("same-day value = %+v", res.points)
	}
}

func TestShareAdjustmentLifecycleAndSellLimit(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	etf, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "510300"})
	if err != nil {
		t.Fatalf("create etf: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: etf.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 50_000,
	}); err != nil {
		t.Fatalf("buy etf: %v", err)
	}
	if list, err := svc.ListShareAdjustments(ctx, owner); err != nil || len(list) != 0 {
		t.Fatalf("empty list = %+v, %v", list, err)
	}

	invalid := []struct {
		name string
		in   ShareAdjustmentInput
	}{
		{"bad kind", ShareAdjustmentInput{Symbol: "510300", Kind: "convert", AdjustDate: "2026-01-06", RatioFrom: 2, RatioTo: 1}},
		{"zero ratio", ShareAdjustmentInput{Symbol: "510300", Kind: domain.LedgerShareAdjustMerge, AdjustDate: "2026-01-06", RatioFrom: 0, RatioTo: 1}},
		{"ratio too large", ShareAdjustmentInput{Symbol: "510300", Kind: domain.LedgerShareAdjustSplit, AdjustDate: "2026-01-06", RatioFrom: 1, RatioTo: MaxShareAdjustRatio + 1}},
		{"merge equal", ShareAdjustmentInput{Symbol: "510300", Kind: domain.LedgerShareAdjustMerge, AdjustDate: "2026-01-06", RatioFrom: 1, RatioTo: 1}},
		{"merge direction", ShareAdjustmentInput{Symbol: "510300", Kind: domain.LedgerShareAdjustMerge, AdjustDate: "2026-01-06", RatioFrom: 1, RatioTo: 2}},
		{"split direction", ShareAdjustmentInput{Symbol: "510300", Kind: domain.LedgerShareAdjustSplit, AdjustDate: "2026-01-06", RatioFrom: 2, RatioTo: 1}},
		{"empty symbol", ShareAdjustmentInput{Kind: domain.LedgerShareAdjustMerge, AdjustDate: "2026-01-06", RatioFrom: 2, RatioTo: 1}},
		{"unknown symbol", ShareAdjustmentInput{Symbol: "999999", Kind: domain.LedgerShareAdjustMerge, AdjustDate: "2026-01-06", RatioFrom: 2, RatioTo: 1}},
		{"cash asset", ShareAdjustmentInput{Symbol: "CASH", Kind: domain.LedgerShareAdjustMerge, AdjustDate: "2026-01-06", RatioFrom: 2, RatioTo: 1}},
		{"long note", ShareAdjustmentInput{Symbol: "510300", Kind: domain.LedgerShareAdjustMerge, AdjustDate: "2026-01-06", RatioFrom: 2, RatioTo: 1, Note: strings.Repeat("好", MaxReturnNoteLen+1)}},
		{"identifier note", ShareAdjustmentInput{Symbol: "510300", Kind: domain.LedgerShareAdjustMerge, AdjustDate: "2026-01-06", RatioFrom: 2, RatioTo: 1, Note: "13800001111"}},
		{"future date", ShareAdjustmentInput{Symbol: "510300", Kind: domain.LedgerShareAdjustMerge, AdjustDate: "2999-01-01", RatioFrom: 2, RatioTo: 1}},
	}
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "CASH"}); err != nil {
		t.Fatalf("create cash asset: %v", err)
	}
	for _, tc := range invalid {
		if _, err := svc.CreateShareAdjustment(ctx, owner, "t", tc.in); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("%s err = %v, want invalid argument", tc.name, err)
		}
	}

	merge, err := svc.CreateShareAdjustment(ctx, owner, "t", ShareAdjustmentInput{
		Symbol: "510300", Kind: domain.LedgerShareAdjustMerge,
		AdjustDate: "2026-01-06", RatioFrom: 2, RatioTo: 1, Note: "份额合并",
	})
	if err != nil || merge.Kind != domain.LedgerShareAdjustMerge || merge.RatioFrom != 2 || merge.RatioTo != 1 || merge.Note != "份额合并" {
		t.Fatalf("create merge = %+v, %v", merge, err)
	}
	list, err := svc.ListShareAdjustments(ctx, owner)
	if err != nil || len(list) != 1 || list[0].ID != merge.ID || list[0].AdjustDate != "2026-01-06" {
		t.Fatalf("list after merge = %+v, %v", list, err)
	}

	if held, err := svc.heldShares(ctx, owner, "510300", "2026-01-05"); err != nil || held != 1_000_000 {
		t.Fatalf("held before merge = %d, %v", held, err)
	}
	if held, err := svc.heldShares(ctx, owner, "510300", "2026-01-06"); err != nil || held != 500_000 {
		t.Fatalf("held after merge = %d, %v", held, err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: etf.ID, TradeDate: "2026-01-06", Direction: domain.LedgerTradeSell,
		SharesScaled: 600_000, PriceScaled: 100_000,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("oversell after merge err = %v", err)
	}

	view, err := svc.ReturnsRange(ctx, owner, "", "2026-01-06")
	if err != nil {
		t.Fatalf("returns after merge: %v", err)
	}
	if len(view.Positions) != 1 || view.Positions[0].SharesScaled != 500_000 || view.Positions[0].CostCents != 50_000 {
		t.Fatalf("post-merge positions = %+v", view.Positions)
	}

	split, err := svc.CreateShareAdjustment(ctx, owner, "t", ShareAdjustmentInput{
		Symbol: "510300", Kind: domain.LedgerShareAdjustSplit,
		AdjustDate: "2026-01-07", RatioFrom: 1, RatioTo: 2, Note: "份额拆分",
	})
	if err != nil || split.Kind != domain.LedgerShareAdjustSplit {
		t.Fatalf("create split = %+v, %v", split, err)
	}
	if held, err := svc.heldShares(ctx, owner, "510300", "2026-01-07"); err != nil || held != 1_000_000 {
		t.Fatalf("held after split = %d, %v", held, err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: etf.ID, TradeDate: "2026-01-07", Direction: domain.LedgerTradeSell,
		SharesScaled: 1_000_000, PriceScaled: 25_000,
	}); err != nil {
		t.Fatalf("sell after split: %v", err)
	}

	other := svc.OwnerRef(2)
	if _, err := svc.AcceptConsent(ctx, other, domain.LedgerConsentPolicyVersion, "127.0.0.1", "t"); err != nil {
		t.Fatalf("consent other: %v", err)
	}
	if err := svc.DeleteShareAdjustment(ctx, other, "t", merge.ID); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("cross-owner delete err = %v", err)
	}
	if err := svc.DeleteShareAdjustment(ctx, owner, "t", merge.ID); err != nil {
		t.Fatalf("delete merge: %v", err)
	}
	if err := svc.DeleteShareAdjustment(ctx, owner, "t", merge.ID); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("delete missing err = %v", err)
	}
	if list, err := svc.ListShareAdjustments(ctx, owner); err != nil || len(list) != 1 || list[0].ID != split.ID {
		t.Fatalf("list after delete = %+v, %v", list, err)
	}
}

func TestShareAdjustmentExportImport(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "510300"}); err != nil {
		t.Fatalf("create asset: %v", err)
	}
	if _, err := svc.CreateShareAdjustment(ctx, owner, "t", ShareAdjustmentInput{
		Symbol: "510300", Kind: domain.LedgerShareAdjustMerge,
		AdjustDate: "2026-01-06", RatioFrom: 2, RatioTo: 1, Note: "合并",
	}); err != nil {
		t.Fatalf("create adjustment: %v", err)
	}
	raw, _, err := svc.Export(ctx, owner, "t", testExportPassphrase)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	raw = decryptedExport(t, raw)
	var payload ExportPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	if len(payload.ShareAdjustments) != 1 || payload.ShareAdjustments[0].RatioFrom != 2 ||
		payload.ShareAdjustments[0].RatioTo != 1 || payload.ShareAdjustments[0].Note != "合并" {
		t.Fatalf("exported share adjustments = %+v", payload.ShareAdjustments)
	}

	// 覆盖导入前额外加一条，导入后应被清掉。
	if _, err := svc.CreateShareAdjustment(ctx, owner, "t", ShareAdjustmentInput{
		Symbol: "510300", Kind: domain.LedgerShareAdjustSplit,
		AdjustDate: "2026-01-07", RatioFrom: 1, RatioTo: 2, Note: "多余拆分",
	}); err != nil {
		t.Fatalf("create extra: %v", err)
	}
	result, err := svc.Import(ctx, owner, "t", raw, ImportModeReplace, testExportPassphrase)
	if err != nil || result.ShareAdjustments != 1 {
		t.Fatalf("import result = %+v, %v", result, err)
	}
	list, err := svc.ListShareAdjustments(ctx, owner)
	if err != nil || len(list) != 1 || list[0].Kind != domain.LedgerShareAdjustMerge ||
		list[0].RatioFrom != 2 || list[0].RatioTo != 1 || list[0].Note != "合并" || list[0].AdjustDate != "2026-01-06" {
		t.Fatalf("restored share adjustments = %+v, %v", list, err)
	}

	// 非法份额调整在清空数据前即被拒绝。
	badCases := []struct {
		name string
		mut  func(*ShareAdjustmentView)
	}{
		{"unknown symbol", func(v *ShareAdjustmentView) { v.Symbol = "999999" }},
		{"plaintext symbol", func(v *ShareAdjustmentView) { v.Symbol = "" }},
		{"bad kind", func(v *ShareAdjustmentView) { v.Kind = "weird" }},
		{"bad direction", func(v *ShareAdjustmentView) { v.RatioFrom, v.RatioTo = 1, 2 }},
		{"bad ratio range", func(v *ShareAdjustmentView) { v.RatioFrom = 0 }},
		{"empty date", func(v *ShareAdjustmentView) { v.AdjustDate = "" }},
		{"long note", func(v *ShareAdjustmentView) { v.Note = strings.Repeat("好", MaxReturnNoteLen+1) }},
		{"identifier note", func(v *ShareAdjustmentView) { v.Note = "13800001111" }},
	}
	for _, tc := range badCases {
		bad := payload
		bad.ShareAdjustments = append([]ShareAdjustmentView(nil), payload.ShareAdjustments...)
		tc.mut(&bad.ShareAdjustments[0])
		badRaw, err := json.Marshal(bad)
		if err != nil {
			t.Fatalf("marshal bad payload: %v", err)
		}
		if _, err := svc.Import(ctx, owner, "t", badRaw, ImportModeReplace, testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("%s import err = %v, want invalid argument", tc.name, err)
		}
	}
	if list, _ := svc.ListShareAdjustments(ctx, owner); len(list) != 1 {
		t.Fatalf("rejected import must not clear data: %+v", list)
	}
}
