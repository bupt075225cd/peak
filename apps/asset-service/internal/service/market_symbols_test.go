package service

import (
	"context"
	"errors"
	"testing"

	"peak/apps/asset-service/internal/marketdata"
	"peak/libs/domain"
)

type fakeSymbolSource struct {
	infos []marketdata.SymbolInfo
	err   error
	calls int
}

func (f *fakeSymbolSource) Name() string { return "fake" }

func (f *fakeSymbolSource) Search(context.Context, string, int) ([]marketdata.SymbolInfo, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.infos, nil
}

func TestSearchSymbolsFallbackToMarketSource(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()
	_ = owner

	source := &fakeSymbolSource{infos: []marketdata.SymbolInfo{
		{Symbol: "601318", Name: "中国平安", Kind: domain.LedgerAssetStock, Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY},
	}}
	svc.SetSymbolSource(source)

	hits, err := svc.SearchSymbols(ctx, "601318")
	if err != nil || len(hits) != 1 {
		t.Fatalf("remote hits = %+v, %v", hits, err)
	}
	if hits[0].Symbol != "601318" || hits[0].Name != "中国平安" || hits[0].Kind != domain.LedgerAssetStock {
		t.Fatalf("hit = %+v", hits[0])
	}
	// 命中结果写回本地字典，后续检索不再依赖远端。
	if row, err := svc.repo.GetSymbol(ctx, "601318"); err != nil || row == nil || row.Name != "中国平安" {
		t.Fatalf("cached symbol = %+v, %v", row, err)
	}
	source.err = errors.New("upstream down")
	calls := source.calls
	if hits, err = svc.SearchSymbols(ctx, "601318"); err != nil || len(hits) != 1 {
		t.Fatalf("cached hits = %+v, %v", hits, err)
	}
	// 本地已精确命中代码，不应再次外呼。
	if source.calls != calls {
		t.Fatalf("cached search should not call source, calls %d -> %d", calls, source.calls)
	}
}

func TestSearchSymbolsMergesAndDegrades(t *testing.T) {
	svc, _ := seedService(t)
	ctx := t.Context()

	// 名称检索：本地有命中但非精确代码时，用远端补齐并去重。
	source := &fakeSymbolSource{infos: []marketdata.SymbolInfo{
		{Symbol: "000001", Name: "平安银行", Kind: domain.LedgerAssetStock, Market: domain.LedgerMarketSZ, Currency: domain.LedgerCurrencyCNY},
		{Symbol: "601318", Name: "中国平安", Kind: domain.LedgerAssetStock, Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY},
	}}
	svc.SetSymbolSource(source)
	hits, err := svc.SearchSymbols(ctx, "平安")
	if err != nil || len(hits) != 2 {
		t.Fatalf("merged hits = %+v, %v", hits, err)
	}
	if hits[0].Symbol != "000001" || hits[1].Symbol != "601318" {
		t.Fatalf("merge order = %+v", hits)
	}

	// 远端失败时只返回本地结果，不向上抛错。
	source.err = errors.New("timeout")
	if hits, err = svc.SearchSymbols(ctx, "招商"); err != nil || len(hits) != 0 {
		t.Fatalf("degraded hits = %+v, %v", hits, err)
	}

	// 单字符不触发远端检索，避免无意义请求。
	source.calls = 0
	if _, err := svc.SearchSymbols(ctx, "6"); err != nil {
		t.Fatalf("short keyword: %v", err)
	}
	if source.calls != 0 {
		t.Fatalf("short keyword should not call source, calls = %d", source.calls)
	}
}

func TestSearchSymbolsCapsResults(t *testing.T) {
	svc, _ := seedService(t)
	ctx := t.Context()

	infos := make([]marketdata.SymbolInfo, 0, 30)
	for i := 0; i < 30; i++ {
		infos = append(infos, marketdata.SymbolInfo{
			Symbol: "9" + string(rune('A'+i)) + "00", Name: "测试标的",
			Kind: domain.LedgerAssetStock, Market: domain.LedgerMarketSZ, Currency: domain.LedgerCurrencyCNY,
		})
	}
	svc.SetSymbolSource(&fakeSymbolSource{infos: infos})
	hits, err := svc.SearchSymbols(ctx, "测试标的")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) > maxSymbolResults {
		t.Fatalf("hits = %d, want <= %d", len(hits), maxSymbolResults)
	}
}
