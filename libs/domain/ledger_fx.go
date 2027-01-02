package domain

import "time"

// LedgerFxRate 外币兑人民币汇率历史（公开市场数据，明文存储）。
//
// Quote 为外币代码（USD/HKD/EUR/JPY），RateMicros 表示 1 单位外币兑人民币，
// 定点 1e-6（如 1 USD = 7.123400 CNY → 7123400）。CNY 恒为 1，不落库。
// 唯一键 (quote, rate_date) 保证重复抓取幂等；rate_date 为汇率报价日（YYYY-MM-DD）。
type LedgerFxRate struct {
	ID         uint64    `gorm:"primaryKey" json:"id"`
	Quote      string    `gorm:"size:8;uniqueIndex:idx_ledger_fx_quote_date,priority:1" json:"quote"`
	RateDate   string    `gorm:"size:10;uniqueIndex:idx_ledger_fx_quote_date,priority:2" json:"rate_date"`
	RateMicros int64     `json:"rate_micros"`
	Source     string    `gorm:"size:24" json:"source"`
	FetchedAt  time.Time `json:"fetched_at"`
}

// LedgerFxQuoteValid 判断是否为支持汇率换算的外币代码。
func LedgerFxQuoteValid(quote string) bool {
	switch quote {
	case LedgerCurrencyUSD, LedgerCurrencyHKD, LedgerCurrencyEUR, LedgerCurrencyJPY:
		return true
	default:
		return false
	}
}

// LedgerFxQuotes 返回需要汇率换算的外币代码（不含 CNY）。
func LedgerFxQuotes() []string {
	return []string{LedgerCurrencyUSD, LedgerCurrencyHKD, LedgerCurrencyEUR, LedgerCurrencyJPY}
}
