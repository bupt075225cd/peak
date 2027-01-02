package domain

import (
	"time"

	"gorm.io/gorm"
)

// ── 资产类别与计价方式 ────────────────────────────────────────
//
// 资产类别决定行情口径与数量精度：
//   - stock：A股/港股/美股，按「股」，价格为成交价/收盘价；
//   - etf：场内基金，按「份」，价格同股票；
//   - fund_otc：场外基金，按「份」，每日净值，支持未知价申购（pending_nav）；
//   - bond：债券，按「张」，行情为净价（市值按全价估算，暂未接应计利息）；
//   - cash：现金/货币基金类，不拉行情，价值即为金额。
const (
	LedgerAssetStock   = "stock"
	LedgerAssetETF     = "etf"
	LedgerAssetFundOTC = "fund_otc"
	LedgerAssetBond    = "bond"
	LedgerAssetCash    = "cash"
)

// 交易市场（仅展示与代码校验，不参与计算）。
const (
	LedgerMarketSH  = "SH"
	LedgerMarketSZ  = "SZ"
	LedgerMarketBJ  = "BJ"
	LedgerMarketHK  = "HK"
	LedgerMarketUS  = "US"
	LedgerMarketOTC = "OTC"
)

// 交易类型（用于资产组成的稳健/长期分桶）：每笔交易只允许选择其一，默认长期。
const (
	LedgerTradeRiskDefault = LedgerRiskLong
	LedgerTradeRiskStable  = LedgerRiskStable
	LedgerTradeRiskLong    = LedgerRiskLong
)

// LedgerTradeRiskValid 判断交易类型枚举是否合法。
func LedgerTradeRiskValid(risk string) bool {
	return risk == LedgerTradeRiskStable || risk == LedgerTradeRiskLong
}

// 交易方向与状态。
const (
	LedgerTradeBuy  = "buy"
	LedgerTradeSell = "sell"

	// LedgerTradeConfirmed 已确认：数量、价格齐全，参与持仓与市值。
	LedgerTradeConfirmed = "confirmed"
	// LedgerTradePendingNAV 场外基金未知价申购：等待 T+1 净值确认，暂不参与持仓。
	LedgerTradePendingNAV = "pending_nav"
)

// 现金调整类型：由公司行为或费用产生，不计入「外部净投入」。
const (
	LedgerCashDividend = "dividend" // 现金分红
	LedgerCashCoupon   = "coupon"   // 债券票息
	LedgerCashFee      = "fee"      // 账户/管理费
	LedgerCashTax      = "tax"      // 税费
	LedgerCashOther    = "other"    // 其他（如利息）
)

// 份额调整类型：基金份额合并（旧份额减少、单价抬升）或拆分（旧份额增加、单价摊薄）。
const (
	LedgerShareAdjustMerge = "merge"
	LedgerShareAdjustSplit = "split"
)

// 手工校准原因（收益页兜底入口）。
const (
	LedgerAdjustMissingQuote = "missing_quote"
	LedgerAdjustPendingNAV   = "pending_nav"
	LedgerAdjustSpecialAsset = "special_asset"
	LedgerAdjustOtherReason  = "other"
)

// MarketSymbol 公共资产字典：代码、名称、类别、市场、币种。
//
// 属于公开市场数据，全站共享、明文存储；用户「持有哪个标的」仍由
// LedgerPortfolioAsset 按 owner_ref 隔离，本表不含任何用户信息。
type MarketSymbol struct {
	Symbol    string    `gorm:"size:32;primaryKey" json:"symbol"`
	Name      string    `gorm:"size:64" json:"name"`
	Kind      string    `gorm:"size:16;index" json:"kind"`
	Market    string    `gorm:"size:8" json:"market"`
	Currency  string    `gorm:"size:8;default:CNY" json:"currency"`
	UpdatedAt time.Time `json:"updated_at"`
}

// MarketQuote 每日收盘价/净值缓存（公开数据，明文）。
//
// PriceScaled 以 1e-4 元为单位的定点整数，避免浮点误差；
// 唯一键 (symbol, trade_date) 保证抓取幂等，重复写入只更新取值。
type MarketQuote struct {
	ID          uint64    `gorm:"primaryKey" json:"id"`
	Symbol      string    `gorm:"size:32;uniqueIndex:idx_market_quote_symbol_date,priority:1" json:"symbol"`
	TradeDate   string    `gorm:"size:10;uniqueIndex:idx_market_quote_symbol_date,priority:2" json:"trade_date"`
	PriceScaled int64     `json:"price_scaled"`
	Source      string    `gorm:"size:16" json:"source"`
	FetchedAt   time.Time `json:"fetched_at"`
}

// LedgerPortfolioAsset 用户资产库条目。
//
// Symbol 明文存放：一是行情按代码全局共享去重，二是便于排障；
// 别名（用户自定义显示名）为密文，持仓关系仍以 owner_ref 隔离。
// 残余风险（可由代码推断持有标的）已在 PIA 中声明。
type LedgerPortfolioAsset struct {
	ID       uint64 `gorm:"primaryKey" json:"id"`
	OwnerRef string `gorm:"size:64;uniqueIndex:idx_ledger_asset_owner_symbol,priority:1" json:"-"`
	RowUID   string `gorm:"size:32" json:"-"`
	Symbol   string `gorm:"size:32;uniqueIndex:idx_ledger_asset_owner_symbol,priority:2" json:"symbol"`

	AliasCipher []byte `json:"-"`
	Kind        string `gorm:"size:16" json:"kind"`
	Market      string `gorm:"size:8" json:"market"`
	Currency    string `gorm:"size:8;default:CNY" json:"currency"`
	Archived    bool   `gorm:"not null;default:false" json:"archived"`

	KeyVersion int       `gorm:"not null;default:1" json:"-"`
	RowMAC     []byte    `json:"-"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// LedgerTrade 交易流水：买入/卖出。
//
// 数量、价格、费用、金额均为密文；日期与方向为明文有限枚举，仅用于排序与索引。
// 场外基金未知价申购时 PriceCipher/AmountCipher 为 0，状态置 pending_nav，
// 待净值确认后回填并转 confirmed（见 service.ConfirmTradeNAV）。
type LedgerTrade struct {
	ID       uint64 `gorm:"primaryKey" json:"id"`
	OwnerRef string `gorm:"size:64;index:idx_ledger_trade_owner_date,priority:1" json:"-"`
	RowUID   string `gorm:"size:32" json:"-"`
	AssetID  uint64 `gorm:"index:idx_ledger_trade_asset" json:"asset_id"`
	Symbol   string `gorm:"size:32" json:"symbol"`

	TradeDate string `gorm:"size:10;index:idx_ledger_trade_owner_date,priority:2" json:"trade_date"`
	Direction string `gorm:"size:8" json:"direction"`
	Status    string `gorm:"size:16" json:"status"`
	// RiskType 交易类型：稳定/长期，仅用于资产组成的四笔钱分桶。
	RiskType string `gorm:"size:16;not null;default:long" json:"risk_type"`

	SharesCipher []byte `json:"-"`
	PriceCipher  []byte `json:"-"`
	FeeCipher    []byte `json:"-"`
	AmountCipher []byte `json:"-"`
	NoteCipher   []byte `json:"-"`

	// MemberID 指向本用户成员标签（可为空）；成员名以密文快照保存，
	// 删除成员后历史交易仍可展示归属（与 LedgerItem 一致）。
	MemberID     *uint64 `gorm:"index" json:"member_id"`
	MemberCipher []byte  `json:"-"`

	KeyVersion int            `gorm:"not null;default:1" json:"-"`
	RowMAC     []byte         `json:"-"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`
}

// LedgerCashAccount 现金账户期初余额（每用户每币种一条）。
//
// 余额不落库：由期初 + 出入金 + 交易 + 现金调整实时推算，避免并发写与对账漂移。
type LedgerCashAccount struct {
	ID       uint64 `gorm:"primaryKey" json:"id"`
	OwnerRef string `gorm:"size:64;uniqueIndex:idx_ledger_cash_account_owner_currency,priority:1" json:"-"`
	RowUID   string `gorm:"size:32" json:"-"`
	Currency string `gorm:"size:8;default:CNY;uniqueIndex:idx_ledger_cash_account_owner_currency,priority:2" json:"currency"`

	OpeningDate   string `gorm:"size:10" json:"opening_date"`
	OpeningCipher []byte `json:"-"`

	KeyVersion int       `gorm:"not null;default:1" json:"-"`
	RowMAC     []byte    `json:"-"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// LedgerCashAdjustment 现金调整：分红、票息、费用、税等。
//
// 与 LedgerCashFlow（外部入金/出金）分开存放：调整会增加或减少现金，
// 但不改变「净投入」，因此计入收益而不是本金。
type LedgerCashAdjustment struct {
	ID       uint64 `gorm:"primaryKey" json:"id"`
	OwnerRef string `gorm:"size:64;index:idx_ledger_cash_adjust_owner_date,priority:1" json:"-"`
	RowUID   string `gorm:"size:32" json:"-"`
	Symbol   string `gorm:"size:32" json:"symbol"`
	Kind     string `gorm:"size:16" json:"kind"`

	AdjustDate   string `gorm:"size:10;index:idx_ledger_cash_adjust_owner_date,priority:2" json:"adjust_date"`
	AmountCipher []byte `json:"-"`
	NoteCipher   []byte `json:"-"`

	// MemberID 指向本用户成员标签（可为空）；成员名以密文快照保存。
	MemberID     *uint64 `gorm:"index" json:"member_id"`
	MemberCipher []byte  `json:"-"`

	KeyVersion int            `gorm:"not null;default:1" json:"-"`
	RowMAC     []byte         `json:"-"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`
}

// LedgerShareAdjustment 份额调整：基金份额合并/拆分。
//
// 按 ratio_to / ratio_from 等比调整持有份额（新份额 = 旧份额 × ratio_to / ratio_from），
// 总成本不变、现金不变、不计入外部净投入；除权日回退价格按反比同步换算，
// 保证合并/拆分日的市值与收益曲线连续。比例与备注为密文。
type LedgerShareAdjustment struct {
	ID       uint64 `gorm:"primaryKey" json:"id"`
	OwnerRef string `gorm:"size:64;index:idx_ledger_share_adjust_owner_date,priority:1" json:"-"`
	RowUID   string `gorm:"size:32" json:"-"`
	Symbol   string `gorm:"size:32" json:"symbol"`
	Kind     string `gorm:"size:8" json:"kind"`

	AdjustDate string `gorm:"size:10;index:idx_ledger_share_adjust_owner_date,priority:2" json:"adjust_date"`

	RatioFromCipher []byte `json:"-"`
	RatioToCipher   []byte `json:"-"`
	NoteCipher      []byte `json:"-"`

	KeyVersion int            `gorm:"not null;default:1" json:"-"`
	RowMAC     []byte         `json:"-"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`
}

// LedgerAssetKindValid 判断资产类别枚举是否合法。
func LedgerAssetKindValid(kind string) bool {
	switch kind {
	case LedgerAssetStock, LedgerAssetETF, LedgerAssetFundOTC, LedgerAssetBond, LedgerAssetCash:
		return true
	}
	return false
}

// LedgerAssetNeedsQuote 判断该类资产是否需要拉取行情。
func LedgerAssetNeedsQuote(kind string) bool {
	return kind != LedgerAssetCash
}

// LedgerAssetKindLabel 返回类别中文名（用于提示文案）。
func LedgerAssetKindLabel(kind string) string {
	switch kind {
	case LedgerAssetStock:
		return "股票"
	case LedgerAssetETF:
		return "场内基金"
	case LedgerAssetFundOTC:
		return "场外基金"
	case LedgerAssetBond:
		return "债券"
	case LedgerAssetCash:
		return "现金"
	}
	return kind
}

// LedgerTradeDirectionValid 判断交易方向枚举是否合法。
func LedgerTradeDirectionValid(direction string) bool {
	return direction == LedgerTradeBuy || direction == LedgerTradeSell
}

// LedgerCashAdjustKindValid 判断现金调整类型是否合法。
func LedgerCashAdjustKindValid(kind string) bool {
	switch kind {
	case LedgerCashDividend, LedgerCashCoupon, LedgerCashFee, LedgerCashTax, LedgerCashOther:
		return true
	}
	return false
}

// LedgerShareAdjustKindValid 判断份额调整类型枚举是否合法。
func LedgerShareAdjustKindValid(kind string) bool {
	return kind == LedgerShareAdjustMerge || kind == LedgerShareAdjustSplit
}

// LedgerAdjustReasonValid 判断手工校准原因是否合法。
func LedgerAdjustReasonValid(reason string) bool {
	switch reason {
	case LedgerAdjustMissingQuote, LedgerAdjustPendingNAV, LedgerAdjustSpecialAsset, LedgerAdjustOtherReason:
		return true
	}
	return false
}
