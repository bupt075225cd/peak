package marketdata

import (
	"context"
	"hash/fnv"
	"time"
)

// MockProvider 离线行情来源：用「代码 + 日期」哈希生成稳定价格。
//
// 用于本地调测与单元测试：同一代码同一天的取值恒定，跨天有小幅波动，
// 但完全不依赖外网。生产环境通过配置切换到真实来源。
type MockProvider struct{}

// NewMock 创建离线行情来源。
func NewMock() *MockProvider { return &MockProvider{} }

// Name 返回来源名。
func (p *MockProvider) Name() string { return "mock" }

// FetchDaily 生成 [from, to] 区间工作日的行情。
func (p *MockProvider) FetchDaily(ctx context.Context, symbols []string, from, to time.Time) ([]Quote, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	days := TradingDays(from, to)
	out := make([]Quote, 0, len(symbols)*len(days))
	for _, symbol := range symbols {
		base := mockBasePrice(symbol)
		for _, day := range days {
			out = append(out, Quote{
				Symbol:      symbol,
				TradeDate:   day.Format(DateLayout),
				PriceScaled: mockPrice(base, symbol, day),
				Source:      p.Name(),
			})
		}
	}
	return out, nil
}

// mockBasePrice 生成 5.0000 ~ 200.0000 元之间的基准价（1e-4 元）。
func mockBasePrice(symbol string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(symbol))
	return 5_0000 + int64(h.Sum64()%195_0000)
}

// mockPrice 在基准价上叠加趋势与噪声，保证同输入同输出。
func mockPrice(base int64, symbol string, day time.Time) int64 {
	dayNum := int64(day.Unix() / 86400)
	h := fnv.New64a()
	_, _ = h.Write([]byte(symbol))
	seed := int64(h.Sum64())
	step := (seed>>16)%11 - 5 // -5 ~ +5 个最小单位（0.0005 元/交易日）
	noise := int64(mockDayHash(symbol, day))%2000 - 1000
	price := base + dayNum%360*step + noise
	if price < 1000 {
		return 1000
	}
	return price
}

func mockDayHash(symbol string, day time.Time) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(symbol))
	_, _ = h.Write([]byte(day.Format(DateLayout)))
	return h.Sum64()
}
