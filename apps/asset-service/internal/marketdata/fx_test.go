package marketdata

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewFxProviderSelector(t *testing.T) {
	provider, err := NewFxProvider(Config{})
	if err != nil || provider.Name() != FxProviderTencent {
		t.Fatalf("default provider = %v, %v", providerName(provider), err)
	}
	provider, err = NewFxProvider(Config{Provider: QuoteProviderMock})
	if err != nil || provider.Name() != FxProviderMock {
		t.Fatalf("mock provider = %v, %v", providerName(provider), err)
	}
	if _, err := NewFxProvider(Config{Provider: "unknown"}); err == nil {
		t.Fatal("unknown provider should error")
	}
}

func providerName(p FxProvider) string {
	if p == nil {
		return ""
	}
	return p.Name()
}

func TestMockFxProviderRates(t *testing.T) {
	provider := NewMockFx()
	rates, err := provider.FetchDaily(context.Background(), []string{"usd", "CNY", "USD", "XYZ"},
		mustDate(t, "2026-01-02"), mustDate(t, "2026-01-05"))
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	// 1/2 周五、1/5 周一，各 1 条 USD；CNY 与不支持的币种跳过。
	if len(rates) != 2 {
		t.Fatalf("rates = %+v", rates)
	}
	for _, r := range rates {
		if r.Quote != "USD" || r.RateMicros != MockFxRates["USD"] || r.Source != FxProviderMock {
			t.Fatalf("rate = %+v", r)
		}
	}
	if _, err := provider.FetchDaily(context.Background(), []string{"USD"},
		mustDate(t, "2026-01-05"), mustDate(t, "2026-01-02")); err != nil {
		t.Fatalf("reversed range: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := provider.FetchDaily(ctx, []string{"USD"}, mustDate(t, "2026-01-05"), mustDate(t, "2026-01-06")); err == nil {
		t.Fatal("canceled context should error")
	}
}

func TestTencentFxProviderDirectAndCross(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		param := r.URL.Query().Get("param")
		switch {
		case len(param) >= len("whUSDCNY") && param[:8] == "whUSDCNY":
			_, _ = fmt.Fprint(w, `{"code":0,"msg":"","data":{"whUSDCNY":{"day":[
				["2026-12-01","7.0000","7.1000","7.2000","6.9000","0"],
				["2026-12-02","7.0000","7.2000","7.3000","6.9000","0"],
				["2026-12-03","7.2000","bad","7.3000","6.9000","0"]
			]}}}`)
		case len(param) >= len("whUSDJPY") && param[:8] == "whUSDJPY":
			_, _ = fmt.Fprint(w, `{"code":0,"msg":"","data":{"whUSDJPY":{"day":[
				["2026-12-01","150.00","150.0000","151.0000","149.0000","0"],
				["2026-12-02","151.00","144.0000","151.0000","149.0000","0"]
			]}}}`)
		case len(param) >= len("whEURCNY") && param[:8] == "whEURCNY":
			_, _ = fmt.Fprint(w, `{"code":0,"msg":"","data":{"whEURCNY":{"day":[
				["2026-12-01","8.0000","8.0500","8.1000","7.9000","0"]
			]}}}`)
		default:
			_, _ = fmt.Fprint(w, `{"code":0,"msg":"","data":{}}`)
		}
	}))
	defer server.Close()

	provider := NewTencentFx(Config{Endpoint: server.URL, Timeout: time.Second})
	rates, err := provider.FetchDaily(context.Background(),
		[]string{"USD", "EUR", "JPY", "CNY", "USD", "GBP"},
		mustDate(t, "2026-12-01"), mustDate(t, "2026-12-03"))
	if err != nil {
		// 不支持的币种会返回错误，但支持的币种仍应产出结果。
		t.Logf("fetch err (expected for GBP): %v", err)
	}
	byKey := map[string]int64{}
	for _, r := range rates {
		byKey[r.Quote+"/"+r.RateDate] = r.RateMicros
	}
	// USD 7.1000 → 7_100_000；7.2000 → 7_200_000；坏价格跳过。
	if byKey["USD/2026-12-01"] != 7_100_000 || byKey["USD/2026-12-02"] != 7_200_000 {
		t.Fatalf("usd rates = %+v", byKey)
	}
	if _, exists := byKey["USD/2026-12-03"]; exists {
		t.Fatalf("bad price should be skipped: %+v", byKey)
	}
	if byKey["EUR/2026-12-01"] != 8_050_000 {
		t.Fatalf("eur rates = %+v", byKey)
	}
	// JPY 交叉：12/01 7.1/150=0.047333、12/02 7.2/144=0.05。
	if byKey["JPY/2026-12-01"] != 47_333 || byKey["JPY/2026-12-02"] != 50_000 {
		t.Fatalf("jpy cross rates = %+v", byKey)
	}
	for _, r := range rates {
		if r.Quote == "JPY" && r.Source != FxSourceTencentCross {
			t.Fatalf("jpy source = %q", r.Source)
		}
	}
	if err == nil {
		t.Fatal("unsupported currency should report error")
	}
}

func TestLatestAtOrBefore(t *testing.T) {
	series := map[string]int64{"2026-12-01": 1, "2026-12-03": 3, "2026-12-05": 5}
	dates := sortedDates(series)
	cases := []struct {
		target string
		want   int64
		ok     bool
	}{
		{"2026-11-30", 0, false},
		{"2026-12-01", 1, true},
		{"2026-12-02", 1, true},
		{"2026-12-04", 3, true},
		{"2026-12-05", 5, true},
		{"2026-12-31", 5, true},
	}
	for _, tc := range cases {
		got, ok := latestAtOrBefore(dates, series, tc.target)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("latestAtOrBefore(%s) = %d, %v; want %d, %v", tc.target, got, ok, tc.want, tc.ok)
		}
	}
}
