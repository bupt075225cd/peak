// Package marketdata 行情来源抽象与实现。
//
// 与识别服务的 provider 设计保持一致：按能力定义接口，通过配置
// marketdata.provider 切换厂商，新增来源只实现 QuoteProvider，不改上层逻辑。
// 行情属于公开数据，可全站共享；本包不接触任何用户与持仓信息。
package marketdata

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Quote 一个标的在一个交易日的收盘价/净值（定点 1e-4 元）。
type Quote struct {
	Symbol      string
	TradeDate   string
	PriceScaled int64
	Source      string
}

// Provider 行情来源接口。
//
// FetchDaily 接受区间而非单日：懒加载需要一次补齐历史缺口，
// 实现方应保证返回的每个点都是真实交易日，不得用周末/节假日补点。
type Provider interface {
	Name() string
	FetchDaily(ctx context.Context, symbols []string, from, to time.Time) ([]Quote, error)
}

// Config 行情来源配置。
type Config struct {
	// Provider 来源名：tencent（默认，真实行情）/ mock（仅离线测试）。
	Provider string
	// Endpoint 覆盖腾讯 K 线地址（内网代理或测试用）。
	Endpoint string
	// FundEndpoint 覆盖场外基金净值地址（内网代理或测试用）。
	FundEndpoint string
	// Timeout 单次上游请求超时，默认 5s。
	Timeout time.Duration
}

// New 按配置创建行情来源。
func New(cfg Config) (Provider, error) {
	switch cfg.Provider {
	case "", QuoteProviderTencent:
		return NewTencent(cfg), nil
	case QuoteProviderMock:
		return NewMock(), nil
	default:
		return nil, fmt.Errorf("未知的行情来源: %q（可选 tencent / mock）", cfg.Provider)
	}
}

// 节假日日历：内置 A 股交易所休市日（holidays.go），并允许通过
// marketdata.holidays 追加配置（法定节假日 / 临时休市）。
// 未配置追加项时仍使用内置日历，不再退化为仅剔除周末。
var (
	holidayMu sync.RWMutex
	holidays  = map[string]struct{}{}
)

// SetHolidays 追加法定休市日列表（YYYY-MM-DD）；空列表或 nil 仅清空追加项，
// 内置 A 股休市日历始终生效。
func SetHolidays(dates []string) error {
	next := make(map[string]struct{}, len(dates))
	for _, raw := range dates {
		date := strings.TrimSpace(raw)
		if date == "" {
			continue
		}
		if _, err := time.Parse(DateLayout, date); err != nil {
			return fmt.Errorf("无效的休市日期 %q（应为 YYYY-MM-DD）", raw)
		}
		next[date] = struct{}{}
	}
	holidayMu.Lock()
	holidays = next
	holidayMu.Unlock()
	return nil
}

// IsTradingDay 判断是否为交易日：周一至周五且不在内置休市日历或追加配置的
// 休市日中。
//
// 调用方仍需容忍上游在临时休市日返回空结果（前向填充处理）。
func IsTradingDay(t time.Time) bool {
	switch t.Weekday() {
	case time.Saturday, time.Sunday:
		return false
	}
	date := t.Format(DateLayout)
	if _, closed := defaultHolidays[date]; closed {
		return false
	}
	holidayMu.RLock()
	_, configured := holidays[date]
	holidayMu.RUnlock()
	return !configured
}

// DateLayout 行情业务日格式。
const DateLayout = "2006-01-02"

// TradingDays 返回 [from, to] 区间内的工作日（升序）。
func TradingDays(from, to time.Time) []time.Time {
	from = time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
	to = time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, to.Location())
	var out []time.Time
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if IsTradingDay(d) {
			out = append(out, d)
		}
	}
	return out
}
