package marketdata

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// 汇率来源与腾讯行情复用同一套公开接口：腾讯外汇日线（whXXXCNY）。
// JPY 没有直接兑人民币的日线，使用 USDCNY / USDJPY 交叉计算。
const (
	FxProviderTencent    = "tencent"
	FxProviderMock       = "mock"
	FxSourceTencentCross = "tencent-cross"

	// fxScale 汇率定点倍数：1e-6，1 外币 = RateMicros / 1e6 CNY。
	fxScale int64 = 1_000_000
	// fxPriceScale 腾讯外汇日线返回 1e-4 定点价格。
	fxPriceScale int64 = 10_000
)

// FxRate 单个外币在某报价日兑人民币的汇率。
type FxRate struct {
	Quote      string
	RateDate   string
	RateMicros int64
	Source     string
}

// FxProvider 汇率来源接口：与行情 Provider 同构，按日批量返回。
type FxProvider interface {
	Name() string
	FetchDaily(ctx context.Context, quotes []string, from, to time.Time) ([]FxRate, error)
}

// NewFxProvider 按配置创建汇率来源。
func NewFxProvider(cfg Config) (FxProvider, error) {
	switch cfg.Provider {
	case "", QuoteProviderTencent:
		return NewTencentFx(cfg), nil
	case QuoteProviderMock:
		return NewMockFx(), nil
	default:
		return nil, fmt.Errorf("未知的行情来源: %q（可选 tencent / mock）", cfg.Provider)
	}
}

// 腾讯外汇代码：直兑人民币的币种。
var tencentFxDirect = map[string]string{
	"USD": "whUSDCNY",
	"HKD": "whHKDCNY",
	"EUR": "whEURCNY",
}

// TencentFxProvider 复用腾讯 K 线接口抓取外汇日线。
type TencentFxProvider struct {
	kline *TencentProvider
}

// NewTencentFx 创建腾讯汇率来源。
func NewTencentFx(cfg Config) *TencentFxProvider {
	return &TencentFxProvider{kline: NewTencent(cfg)}
}

// Name 返回来源名。
func (p *TencentFxProvider) Name() string { return FxProviderTencent }

// FetchDaily 抓取 [from, to] 区间内各币种兑人民币的日度汇率。
//
// 单个币种失败不阻断其他币种；全部失败时返回首个错误。上游只返回实际报价日，
// 非报价日由调用方按「不晚于目标日的最近汇率」取值。
func (p *TencentFxProvider) FetchDaily(ctx context.Context, quotes []string, from, to time.Time) ([]FxRate, error) {
	from = dateOnly(from)
	to = dateOnly(to)
	if to.Before(from) {
		return nil, nil
	}
	fromStr, toStr := from.Format(DateLayout), to.Format(DateLayout)
	out := make([]FxRate, 0, len(quotes))
	var firstErr error

	// 按上游代码缓存同一次请求的日线，避免 JPY 交叉重复抓取 USDCNY。
	seriesCache := map[string]map[string]int64{}
	loadSeries := func(code string) (map[string]int64, error) {
		if cached, ok := seriesCache[code]; ok {
			return cached, nil
		}
		rows, err := p.kline.fetchKline(ctx, code, code, from, to)
		if err != nil {
			return nil, err
		}
		m := make(map[string]int64, len(rows))
		for _, row := range rows {
			if row.TradeDate < fromStr || row.TradeDate > toStr || row.PriceScaled <= 0 {
				continue
			}
			m[row.TradeDate] = row.PriceScaled * (fxScale / fxPriceScale)
		}
		seriesCache[code] = m
		return m, nil
	}

	seen := map[string]bool{}
	for _, raw := range quotes {
		quote := strings.ToUpper(strings.TrimSpace(raw))
		if quote == "" || quote == "CNY" || seen[quote] {
			continue
		}
		seen[quote] = true
		if code, ok := tencentFxDirect[quote]; ok {
			series, err := loadSeries(code)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			for _, date := range sortedDates(series) {
				out = append(out, FxRate{Quote: quote, RateDate: date, RateMicros: series[date], Source: FxProviderTencent})
			}
			continue
		}
		if quote == "JPY" {
			usdCny, err := loadSeries("whUSDCNY")
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			usdJpy, err := loadSeries("whUSDJPY")
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			cnyDates := sortedDates(usdCny)
			if len(cnyDates) == 0 {
				continue
			}
			for _, date := range sortedDates(usdJpy) {
				jpyMicros := usdJpy[date]
				if jpyMicros <= 0 {
					continue
				}
				cnyMicros, ok := latestAtOrBefore(cnyDates, usdCny, date)
				if !ok {
					continue
				}
				rate := (cnyMicros*fxScale + jpyMicros/2) / jpyMicros
				if rate <= 0 {
					continue
				}
				out = append(out, FxRate{Quote: quote, RateDate: date, RateMicros: rate, Source: FxSourceTencentCross})
			}
			continue
		}
		if firstErr == nil {
			firstErr = fmt.Errorf("不支持的汇率币种: %q", quote)
		}
	}
	return out, firstErr
}

func sortedDates(series map[string]int64) []string {
	dates := make([]string, 0, len(series))
	for date := range series {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	return dates
}

// latestAtOrBefore 取不晚于目标日的最近一个汇率（按日期升序的 series 二分查找）。
func latestAtOrBefore(dates []string, series map[string]int64, target string) (int64, bool) {
	idx := sort.Search(len(dates), func(i int) bool { return dates[i] > target })
	if idx == 0 {
		return 0, false
	}
	return series[dates[idx-1]], true
}

// MockFxProvider 离线汇率来源：固定汇率用于测试与本地调测。
type MockFxProvider struct{}

// NewMockFx 创建离线汇率来源。
func NewMockFx() *MockFxProvider { return &MockFxProvider{} }

// Name 返回来源名。
func (p *MockFxProvider) Name() string { return FxProviderMock }

// MockFxRates 各币种固定汇率（1 外币兑人民币，定点 1e-6）。
var MockFxRates = map[string]int64{
	"USD": 7_000_000,
	"HKD": 900_000,
	"EUR": 7_800_000,
	"JPY": 50_000,
}

// FetchDaily 为区间内每个工作日生成固定汇率。
func (p *MockFxProvider) FetchDaily(ctx context.Context, quotes []string, from, to time.Time) ([]FxRate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	from = dateOnly(from)
	to = dateOnly(to)
	if to.Before(from) {
		return nil, nil
	}
	var out []FxRate
	seen := map[string]bool{}
	for _, raw := range quotes {
		quote := strings.ToUpper(strings.TrimSpace(raw))
		if quote == "" || quote == "CNY" || seen[quote] {
			continue
		}
		rate, ok := MockFxRates[quote]
		if !ok {
			continue
		}
		seen[quote] = true
		for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
			if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
				continue
			}
			out = append(out, FxRate{
				Quote: quote, RateDate: day.Format(DateLayout), RateMicros: rate, Source: FxProviderMock,
			})
		}
	}
	return out, nil
}
