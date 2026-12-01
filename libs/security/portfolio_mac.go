package security

import (
	"strconv"
	"time"
)

// 本文件为「自动化资产核算」新增表的行 MAC 规范化定义。
// 设计原则与既有账本一致：明文列 + 密文摘要全部参与，任何一处被改写都能检出；
// 时间统一经 RowTime 规整到微秒，避免数据库精度截断导致回读校验失败。

// AssetRow 用户资产库条目参与行 MAC 的字段集合。
type AssetRow struct {
	OwnerRef    string
	RowUID      string
	Symbol      string
	Kind        string
	Market      string
	Currency    string
	Archived    bool
	KeyVersion  int
	UpdatedAt   time.Time
	AliasCipher []byte
}

// Canonical 生成资产条目的规范化字节串。
func (r AssetRow) Canonical() []byte {
	return Canonical(
		"portfolio_asset",
		r.OwnerRef,
		r.RowUID,
		r.Symbol,
		r.Kind,
		r.Market,
		r.Currency,
		strconv.FormatBool(r.Archived),
		strconv.Itoa(r.KeyVersion),
		strconv.FormatInt(RowTime(r.UpdatedAt).UnixNano(), 10),
		Digest(r.AliasCipher),
	)
}

// TradeRow 交易流水参与行 MAC 的字段集合。
type TradeRow struct {
	OwnerRef     string
	RowUID       string
	AssetID      uint64
	Symbol       string
	TradeDate    string
	Direction    string
	Status       string
	KeyVersion   int
	UpdatedAt    time.Time
	SharesCipher []byte
	PriceCipher  []byte
	FeeCipher    []byte
	AmountCipher []byte
	NoteCipher   []byte
}

// Canonical 生成交易流水的规范化字节串。
func (r TradeRow) Canonical() []byte {
	return Canonical(
		"portfolio_trade",
		r.OwnerRef,
		r.RowUID,
		strconv.FormatUint(r.AssetID, 10),
		r.Symbol,
		r.TradeDate,
		r.Direction,
		r.Status,
		strconv.Itoa(r.KeyVersion),
		strconv.FormatInt(RowTime(r.UpdatedAt).UnixNano(), 10),
		Digest(r.SharesCipher),
		Digest(r.PriceCipher),
		Digest(r.FeeCipher),
		Digest(r.AmountCipher),
		Digest(r.NoteCipher),
	)
}

// CashAccountRow 期初现金参与行 MAC 的字段集合。
type CashAccountRow struct {
	OwnerRef      string
	RowUID        string
	Currency      string
	OpeningDate   string
	KeyVersion    int
	UpdatedAt     time.Time
	OpeningCipher []byte
}

// Canonical 生成期初现金的规范化字节串。
func (r CashAccountRow) Canonical() []byte {
	return Canonical(
		"portfolio_cash_account",
		r.OwnerRef,
		r.RowUID,
		r.Currency,
		r.OpeningDate,
		strconv.Itoa(r.KeyVersion),
		strconv.FormatInt(RowTime(r.UpdatedAt).UnixNano(), 10),
		Digest(r.OpeningCipher),
	)
}

// CashAdjustRow 现金调整（分红/票息/费用/税）参与行 MAC 的字段集合。
type CashAdjustRow struct {
	OwnerRef     string
	RowUID       string
	Symbol       string
	Kind         string
	AdjustDate   string
	KeyVersion   int
	UpdatedAt    time.Time
	AmountCipher []byte
	NoteCipher   []byte
}

// Canonical 生成现金调整的规范化字节串。
func (r CashAdjustRow) Canonical() []byte {
	return Canonical(
		"portfolio_cash_adjustment",
		r.OwnerRef,
		r.RowUID,
		r.Symbol,
		r.Kind,
		r.AdjustDate,
		strconv.Itoa(r.KeyVersion),
		strconv.FormatInt(RowTime(r.UpdatedAt).UnixNano(), 10),
		Digest(r.AmountCipher),
		Digest(r.NoteCipher),
	)
}
