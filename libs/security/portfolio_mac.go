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
	RiskType     string
	KeyVersion   int
	UpdatedAt    time.Time
	SharesCipher []byte
	PriceCipher  []byte
	FeeCipher    []byte
	AmountCipher []byte
	NoteCipher   []byte
	MemberID     uint64
	MemberCipher []byte
}

// Canonical 生成交易流水的规范化字节串。
func (r TradeRow) Canonical() []byte {
	return r.canonicalWith(strconv.FormatInt(RowTime(r.UpdatedAt).UnixNano(), 10), true, true)
}

// legacyCanonicalNoMember 成员归属与交易类型上线前的算法，供旧交易行校验兜底。
func (r TradeRow) legacyCanonicalNoMember() []byte {
	return r.canonicalWith(strconv.FormatInt(RowTime(r.UpdatedAt).UnixNano(), 10), false, false)
}

// legacyCanonicalNoRisk 交易类型上线前（已含成员归属）的算法。
func (r TradeRow) legacyCanonicalNoRisk() []byte {
	return r.canonicalWith(strconv.FormatInt(RowTime(r.UpdatedAt).UnixNano(), 10), true, false)
}

func (r TradeRow) canonicalWith(at string, withMember, withRisk bool) []byte {
	parts := []string{
		"portfolio_trade",
		r.OwnerRef,
		r.RowUID,
		strconv.FormatUint(r.AssetID, 10),
		r.Symbol,
		r.TradeDate,
		r.Direction,
		r.Status,
		strconv.Itoa(r.KeyVersion),
		at,
		Digest(r.SharesCipher),
		Digest(r.PriceCipher),
		Digest(r.FeeCipher),
		Digest(r.AmountCipher),
		Digest(r.NoteCipher),
	}
	if withMember {
		parts = append(parts, strconv.FormatUint(r.MemberID, 10), Digest(r.MemberCipher))
	}
	if withRisk {
		parts = append(parts, r.RiskType)
	}
	return Canonical(parts...)
}

// VerifyTradeMAC 校验交易行 MAC：兼容无成员归属/无交易类型的旧算法。
// 旧算法不含交易类型，仅对默认（long 或空）类型兜底，避免绕过类型字段校验。
func (k *Keys) VerifyTradeMAC(row TradeRow, mac []byte) bool {
	if k.VerifyRowMAC(row.Canonical(), mac) {
		return true
	}
	if row.RiskType != "" && row.RiskType != "long" {
		return false
	}
	if k.VerifyRowMAC(row.legacyCanonicalNoRisk(), mac) {
		return true
	}
	if row.MemberID != 0 || len(row.MemberCipher) != 0 {
		return false
	}
	return k.VerifyRowMAC(row.legacyCanonicalNoMember(), mac)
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
	MemberID     uint64
	MemberCipher []byte
}

// Canonical 生成现金调整的规范化字节串。
func (r CashAdjustRow) Canonical() []byte {
	return r.canonicalWith(strconv.FormatInt(RowTime(r.UpdatedAt).UnixNano(), 10), true)
}

// legacyCanonical 成员归属上线前的算法：不含成员字段。
func (r CashAdjustRow) legacyCanonical() []byte {
	return r.canonicalWith(strconv.FormatInt(RowTime(r.UpdatedAt).UnixNano(), 10), false)
}

func (r CashAdjustRow) canonicalWith(at string, withMember bool) []byte {
	parts := []string{
		"portfolio_cash_adjustment",
		r.OwnerRef,
		r.RowUID,
		r.Symbol,
		r.Kind,
		r.AdjustDate,
		strconv.Itoa(r.KeyVersion),
		at,
		Digest(r.AmountCipher),
		Digest(r.NoteCipher),
	}
	if withMember {
		parts = append(parts, strconv.FormatUint(r.MemberID, 10), Digest(r.MemberCipher))
	}
	return Canonical(parts...)
}

// ShareAdjustRow 份额调整（合并/拆分）参与行 MAC 的字段集合。
type ShareAdjustRow struct {
	OwnerRef        string
	RowUID          string
	Symbol          string
	Kind            string
	AdjustDate      string
	KeyVersion      int
	UpdatedAt       time.Time
	RatioFromCipher []byte
	RatioToCipher   []byte
	NoteCipher      []byte
}

// Canonical 生成份额调整的规范化字节串。
func (r ShareAdjustRow) Canonical() []byte {
	return Canonical(
		"portfolio_share_adjustment",
		r.OwnerRef,
		r.RowUID,
		r.Symbol,
		r.Kind,
		r.AdjustDate,
		strconv.Itoa(r.KeyVersion),
		strconv.FormatInt(RowTime(r.UpdatedAt).UnixNano(), 10),
		Digest(r.RatioFromCipher),
		Digest(r.RatioToCipher),
		Digest(r.NoteCipher),
	)
}

// VerifyCashAdjustMAC 校验现金调整行 MAC：无成员归属的旧行回退到旧算法。
func (k *Keys) VerifyCashAdjustMAC(row CashAdjustRow, mac []byte) bool {
	if k.VerifyRowMAC(row.Canonical(), mac) {
		return true
	}
	if row.MemberID != 0 || len(row.MemberCipher) != 0 {
		return false
	}
	return k.VerifyRowMAC(row.legacyCanonical(), mac)
}
