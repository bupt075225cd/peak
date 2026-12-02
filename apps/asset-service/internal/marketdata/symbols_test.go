package marketdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"peak/libs/domain"
)

func newEastmoneyFixture(t *testing.T, body string, status int) (*httptest.Server, *url.Values) {
	t.Helper()
	got := &url.Values{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*got = r.URL.Query()
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing User-Agent")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func TestEastmoneySymbolSourceSearch(t *testing.T) {
	body := `{"QuotationCodeTable":{"Data":[
		{"Code":"600519","Name":"贵州茅台","Classify":"AStock","MktNum":"1"},
		{"Code":"000001","Name":"平安银行","Classify":"AStock","MktNum":"0"},
		{"Code":"510300","Name":"沪深300ETF华泰柏瑞","Classify":"Fund","MktNum":"1"},
		{"Code":"110011","Name":"易方达优质精选混合","Classify":"OTCFUND","MktNum":"150"},
		{"Code":"019547","Name":"16国债19","Classify":"Bond","MktNum":"1"},
		{"Code":"00700","Name":"腾讯控股","Classify":"HK","MktNum":"116"},
		{"Code":"AAPL","Name":"苹果","Classify":"US","MktNum":"105"},
		{"Code":"000001","Name":"上证指数","Classify":"Index","MktNum":"1"},
		{"Code":"600000","Name":"","Classify":"AStock","MktNum":"1"},
		{"Code":"bad symbol!","Name":"非法代码","Classify":"AStock","MktNum":"1"}
	]}}`
	srv, got := newEastmoneyFixture(t, body, http.StatusOK)
	src, err := NewSymbolSource(SymbolConfig{Provider: SymbolSourceEastmoney, Endpoint: srv.URL, Timeout: time.Second})
	if err != nil {
		t.Fatalf("new source: %v", err)
	}
	if src.Name() != SymbolSourceEastmoney {
		t.Fatalf("name = %q", src.Name())
	}

	infos, err := src.Search(context.Background(), "600519", 20)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	want := []SymbolInfo{
		{Symbol: "600519", Name: "贵州茅台", Kind: domain.LedgerAssetStock, Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY},
		{Symbol: "000001", Name: "平安银行", Kind: domain.LedgerAssetStock, Market: domain.LedgerMarketSZ, Currency: domain.LedgerCurrencyCNY},
		{Symbol: "510300", Name: "沪深300ETF华泰柏瑞", Kind: domain.LedgerAssetETF, Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY},
		{Symbol: "110011", Name: "易方达优质精选混合", Kind: domain.LedgerAssetFundOTC, Market: domain.LedgerMarketOTC, Currency: domain.LedgerCurrencyCNY},
		{Symbol: "019547", Name: "16国债19", Kind: domain.LedgerAssetBond, Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY},
		{Symbol: "00700", Name: "腾讯控股", Kind: domain.LedgerAssetStock, Market: domain.LedgerMarketHK, Currency: domain.LedgerCurrencyHKD},
		{Symbol: "AAPL", Name: "苹果", Kind: domain.LedgerAssetStock, Market: domain.LedgerMarketUS, Currency: domain.LedgerCurrencyUSD},
	}
	if len(infos) != len(want) {
		t.Fatalf("infos = %d, want %d: %+v", len(infos), len(want), infos)
	}
	for i := range want {
		if infos[i] != want[i] {
			t.Fatalf("info[%d] = %+v, want %+v", i, infos[i], want[i])
		}
	}

	// 请求参数：联想检索 + 公开 token + 数量上限。
	if got.Get("input") != "600519" || got.Get("type") != "14" || got.Get("token") == "" || got.Get("count") != "20" {
		t.Fatalf("query = %v", got.Encode())
	}

	// 数量上限生效（截断在去重之后）。
	limited, err := src.Search(context.Background(), "600519", 2)
	if err != nil || len(limited) != 2 {
		t.Fatalf("limited = %+v, %v", limited, err)
	}
}

func TestEastmoneySymbolSourceErrors(t *testing.T) {
	// 空关键字不发起请求。
	srv, got := newEastmoneyFixture(t, `{}`, http.StatusOK)
	src, err := NewSymbolSource(SymbolConfig{Provider: SymbolSourceEastmoney, Endpoint: srv.URL})
	if err != nil {
		t.Fatalf("new source: %v", err)
	}
	if infos, err := src.Search(context.Background(), "  ", 10); err != nil || len(infos) != 0 {
		t.Fatalf("empty keyword = %+v, %v", infos, err)
	}
	if got.Get("input") != "" {
		t.Fatalf("empty keyword should not call upstream: %v", got.Encode())
	}

	failSrv, _ := newEastmoneyFixture(t, `oops`, http.StatusBadGateway)
	failSrc, _ := NewSymbolSource(SymbolConfig{Provider: SymbolSourceEastmoney, Endpoint: failSrv.URL})
	if _, err := failSrc.Search(context.Background(), "600519", 10); err == nil {
		t.Fatal("expected http error")
	}

	badSrv, _ := newEastmoneyFixture(t, `{not-json`, http.StatusOK)
	badSrc, _ := NewSymbolSource(SymbolConfig{Provider: SymbolSourceEastmoney, Endpoint: badSrv.URL})
	if _, err := badSrc.Search(context.Background(), "600519", 10); err == nil {
		t.Fatal("expected decode error")
	}
}

func TestSymbolSourceSelector(t *testing.T) {
	src, err := NewSymbolSource(SymbolConfig{})
	if err != nil || src.Name() != SymbolSourceMock {
		t.Fatalf("default source = %v, %v", src, err)
	}
	infos, err := src.Search(context.Background(), "600519", 10)
	if err != nil || infos != nil {
		t.Fatalf("mock search = %+v, %v", infos, err)
	}
	if _, err := NewSymbolSource(SymbolConfig{Provider: "tushare"}); err == nil {
		t.Fatal("unknown provider should fail")
	}
	// 未配置 endpoint 时使用内置地址（仅校验构造成功，不发起请求）。
	if src, err := NewSymbolSource(SymbolConfig{Provider: SymbolSourceEastmoney}); err != nil || src.Name() != SymbolSourceEastmoney {
		t.Fatalf("eastmoney source = %v, %v", src, err)
	}
}
