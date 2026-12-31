package marketdata

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func mustDate(t *testing.T, value string) time.Time {
	t.Helper()
	day, err := time.Parse(DateLayout, value)
	if err != nil {
		t.Fatalf("parse date %q: %v", value, err)
	}
	return day
}

func TestTencentSymbolCode(t *testing.T) {
	cases := map[string]string{
		"600519": "sh600519",
		"512880": "sh512880",
		"000001": "sz000001",
		"159915": "sz159915",
		"110011": "sz110011",
		"430047": "bj430047",
		"00700":  "hk00700",
		"AAPL":   "usAAPL",
		"BRK.B":  "usBRK.B",
	}
	for input, want := range cases {
		got, ok := tencentSymbolCode(input)
		if !ok || got != want {
			t.Fatalf("tencentSymbolCode(%q) = %q, %v; want %q", input, got, ok, want)
		}
	}
	if code, ok := tencentSymbolCode("bad symbol!"); ok {
		t.Fatalf("invalid symbol mapped to %q", code)
	}
}

func TestParsePriceScaled(t *testing.T) {
	cases := []struct {
		raw    string
		want   int64
		wantOK bool
	}{
		{"1513.00", 15_130_000, true},
		{"4.0524", 40_524, true},
		{"0.5", 5_000, true},
		{".5", 5_000, true},
		{"1.00005", 10_001, true},
		{"1.00004", 10_000, true},
		{"0.0000", 0, false},
		{"-1.00", 0, false},
		{"", 0, false},
		{"abc", 0, false},
		{"1..2", 0, false},
	}
	for _, tc := range cases {
		got, ok := parsePriceScaled(tc.raw)
		if got != tc.want || ok != tc.wantOK {
			t.Fatalf("parsePriceScaled(%q) = %d, %v; want %d, %v", tc.raw, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestTencentFetchDailyKline(t *testing.T) {
	var gotParam string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotParam = r.URL.Query().Get("param")
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing user agent")
		}
		_, _ = fmt.Fprint(w, `{"code":0,"msg":"","data":{"sh600519":{"day":[
			["2026-11-24","1400.000","1400.000","1410.000","1390.000","1"],
			["2026-11-25","1458.000","1474.840","1480.000","1447.000","2"],
			["2026-11-26","1470.000","bad","1473.000","1456.000","3"],
			["2026-12-05","1480.000","1490.500","1495.000","1475.000","4"]
		]}}}`)
	}))
	defer server.Close()

	provider := NewTencent(Config{Endpoint: server.URL, Timeout: time.Second})
	quotes, err := provider.FetchDaily(context.Background(), []string{"600519"},
		mustDate(t, "2026-11-25"), mustDate(t, "2026-12-04"))
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if !strings.Contains(gotParam, "sh600519,day,2026-11-25,2026-12-04") {
		t.Fatalf("param = %q", gotParam)
	}
	if len(quotes) != 1 || quotes[0].PriceScaled != 14_748_400 || quotes[0].Source != QuoteProviderTencent {
		t.Fatalf("quotes = %+v", quotes)
	}
	if quotes[0].TradeDate != "2026-11-25" || quotes[0].Symbol != "600519" {
		t.Fatalf("quote = %+v", quotes[0])
	}
}

func TestTencentFundFallbackAndPagination(t *testing.T) {
	var fundCalls int
	var fundQueries []url.Values
	var fundHeaders []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/kline":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"sz110011":{"day":[]}}}`)
		case "/fund":
			fundCalls++
			fundQueries = append(fundQueries, r.URL.Query())
			fundHeaders = append(fundHeaders, r.Header.Get("Referer"))
			if r.URL.Query().Get("pageIndex") == "1" {
				rows := make([]string, 0, 20)
				for i := 0; i < 20; i++ {
					rows = append(rows, fmt.Sprintf(`{"FSRQ":"2026-11-%02d","DWJZ":"1.%04d"}`, 20-i, i))
				}
				_, _ = fmt.Fprintf(w, `{"Data":{"LSJZList":[%s]},"TotalCount":25}`, strings.Join(rows, ","))
				return
			}
			_, _ = fmt.Fprint(w, `{"Data":{"LSJZList":[
				{"FSRQ":"2026-10-31","DWJZ":"1.2000"},
				{"FSRQ":"2026-10-30","DWJZ":"1.2100"},
				{"FSRQ":"2026-10-29","DWJZ":"1.2200"},
				{"FSRQ":"2026-10-28","DWJZ":"1.2300"},
				{"FSRQ":"2026-10-27","DWJZ":"1.2400"}
			]},"TotalCount":25}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	provider := NewTencent(Config{Endpoint: server.URL + "/kline", FundEndpoint: server.URL + "/fund", Timeout: time.Second})
	quotes, err := provider.FetchDaily(context.Background(), []string{"110011"},
		mustDate(t, "2026-01-01"), mustDate(t, "2026-12-04"))
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if fundCalls != 2 || len(quotes) != 25 {
		t.Fatalf("fundCalls = %d, quotes = %d", fundCalls, len(quotes))
	}
	for i, query := range fundQueries {
		if query.Get("fundCode") != "110011" || query.Get("pageSize") != "20" {
			t.Fatalf("fund query %d = %v", i, query)
		}
		if query.Get("startDate") != "2026-01-01" || query.Get("endDate") != "2026-12-04" {
			t.Fatalf("fund range %d = %v", i, query)
		}
		if fundHeaders[i] != eastmoneyFundReferer {
			t.Fatalf("fund referer %d = %q", i, fundHeaders[i])
		}
	}
	if quotes[0].Source != "eastmoney-fund" || quotes[0].PriceScaled != 10_000 {
		t.Fatalf("fund quote = %+v", quotes[0])
	}
}

func TestTencentMoneyFundUsesUnitNAV(t *testing.T) {
	cases := []struct {
		name     string
		fundType string
		syType   string
	}{
		{name: "fund type 005", fundType: "005", syType: "每万份收益"},
		{name: "sy type fallback", fundType: "", syType: "每万份收益"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/kline" {
					_, _ = fmt.Fprint(w, `{"code":0,"data":{"sz001821":{"day":[]}}}`)
					return
				}
				_, _ = fmt.Fprintf(w, `{"Data":{"LSJZList":[{"FSRQ":"2026-12-30","DWJZ":"0.3584","LJJZ":"1.2730"}],"FundType":%q,"SYType":%q},"TotalCount":1}`, tc.fundType, tc.syType)
			}))
			defer server.Close()

			provider := NewTencent(Config{Endpoint: server.URL + "/kline", FundEndpoint: server.URL + "/fund", Timeout: time.Second})
			quotes, err := provider.FetchDaily(context.Background(), []string{"001821"},
				mustDate(t, "2026-12-01"), mustDate(t, "2026-12-31"))
			if err != nil {
				t.Fatalf("fetch: %v", err)
			}
			if len(quotes) != 1 || quotes[0].PriceScaled != 10_000 || quotes[0].TradeDate != "2026-12-30" {
				t.Fatalf("quotes = %+v", quotes)
			}
		})
	}
}

func TestTencentKlineWinsWithoutFundRequest(t *testing.T) {
	fundCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fund" {
			fundCalls++
			_, _ = fmt.Fprint(w, `{"Data":{"LSJZList":[{"FSRQ":"2026-12-04","DWJZ":"1.0000"}]},"TotalCount":1}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"code":0,"data":{"sz159915":{"day":[["2026-12-04","1.000","1.234","1.300","0.900","1"]]}}}`)
	}))
	defer server.Close()

	provider := NewTencent(Config{Endpoint: server.URL, FundEndpoint: server.URL + "/fund", Timeout: time.Second})
	quotes, err := provider.FetchDaily(context.Background(), []string{"159915"},
		mustDate(t, "2026-12-01"), mustDate(t, "2026-12-04"))
	if err != nil || len(quotes) != 1 || fundCalls != 0 {
		t.Fatalf("quotes = %+v, err = %v, fundCalls = %d", quotes, err, fundCalls)
	}
}

func TestTencentBondRetriesAlternateExchange(t *testing.T) {
	var params []string
	fundCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fund" {
			fundCalls++
			_, _ = fmt.Fprint(w, `{"Data":{"LSJZList":[]},"TotalCount":0}`)
			return
		}
		param := r.URL.Query().Get("param")
		params = append(params, param)
		if strings.HasPrefix(param, "sh019547") {
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"sh019547":{"day":[["2026-12-04","100.120","100.250","100.300","100.100","1"]]}}}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"code":0,"data":{"sz019547":{"day":[]}}}`)
	}))
	defer server.Close()

	provider := NewTencent(Config{Endpoint: server.URL + "/kline", FundEndpoint: server.URL + "/fund", Timeout: time.Second})
	quotes, err := provider.FetchDaily(context.Background(), []string{"019547"},
		mustDate(t, "2026-12-01"), mustDate(t, "2026-12-04"))
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(params) != 2 || !strings.HasPrefix(params[0], "sz019547") || !strings.HasPrefix(params[1], "sh019547") {
		t.Fatalf("params = %v", params)
	}
	if len(quotes) != 1 || quotes[0].PriceScaled != 1_002_500 || fundCalls != 0 {
		t.Fatalf("quotes = %+v, fundCalls = %d", quotes, fundCalls)
	}
}

func TestAlternateTencentCode(t *testing.T) {
	cases := []struct {
		symbol  string
		primary string
		want    string
		ok      bool
	}{
		{"019547", "sz019547", "sh019547", true},
		{"110059", "sz110059", "sh110059", true},
		{"000001", "sz000001", "", false},
		{"600519", "sh600519", "", false},
	}
	for _, tc := range cases {
		got, ok := alternateTencentCode(tc.symbol, tc.primary)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("alternateTencentCode(%q, %q) = %q, %v; want %q, %v",
				tc.symbol, tc.primary, got, ok, tc.want, tc.ok)
		}
	}
}

func TestTencentFetchErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "status":
			w.WriteHeader(http.StatusBadGateway)
		case "json":
			_, _ = fmt.Fprint(w, "{")
		case "code":
			_, _ = fmt.Fprint(w, `{"code":1,"msg":"bad symbol"}`)
		default:
			_, _ = fmt.Fprint(w, `{"code":0,"data":{}}`)
		}
	}))
	defer server.Close()

	for _, mode := range []string{"status", "json", "code"} {
		provider := NewTencent(Config{Endpoint: server.URL + "/" + mode, Timeout: time.Second})
		if _, err := provider.FetchDaily(context.Background(), []string{"600519"},
			mustDate(t, "2026-12-01"), mustDate(t, "2026-12-04")); err == nil {
			t.Fatalf("mode %s: expected error", mode)
		}
	}
}

func TestTencentFundErrorWhenKlineMissing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fund" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = fmt.Fprint(w, `{"code":0,"data":{"sz110011":{"day":[]}}}`)
	}))
	defer server.Close()

	provider := NewTencent(Config{Endpoint: server.URL, FundEndpoint: server.URL + "/fund", Timeout: time.Second})
	if _, err := provider.FetchDaily(context.Background(), []string{"110011"},
		mustDate(t, "2026-12-01"), mustDate(t, "2026-12-04")); err == nil {
		t.Fatal("expected fund fetch error")
	}
}

func TestTencentSkipsUnsupportedSymbol(t *testing.T) {
	provider := NewTencent(Config{Endpoint: "http://127.0.0.1:1", Timeout: 50 * time.Millisecond})
	quotes, err := provider.FetchDaily(context.Background(), []string{"bad symbol!"},
		mustDate(t, "2026-12-01"), mustDate(t, "2026-12-04"))
	if err != nil || len(quotes) != 0 {
		t.Fatalf("quotes = %+v, err = %v", quotes, err)
	}
}

func TestNewQuoteProvider(t *testing.T) {
	defaults, err := New(Config{})
	if err != nil || defaults.Name() != QuoteProviderTencent {
		t.Fatalf("default = %v, %v", defaults, err)
	}
	mock, err := New(Config{Provider: QuoteProviderMock})
	if err != nil || mock.Name() != QuoteProviderMock {
		t.Fatalf("mock = %v, %v", mock, err)
	}
	if _, err := New(Config{Provider: "sina"}); err == nil {
		t.Fatal("unknown provider must fail")
	}
}
