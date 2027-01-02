package domain

import (
	"time"

	"gorm.io/gorm"
)

// 账本分类（准标识符，明文存储用于索引与分组；子类与金额等敏感字段一律密文）。
const (
	LedgerCategoryLiquid     = "liquid"     // 流动资金
	LedgerCategoryFixed      = "fixed"      // 固定资产
	LedgerCategoryInvestment = "investment" // 投资理财
	LedgerCategoryReceivable = "receivable" // 应收款
	LedgerCategoryLiability  = "liability"  // 负债
)

// 资产类型（风险/流动性标签），仅作展示与筛选。
const (
	LedgerRiskCash   = "cash"   // 活钱
	LedgerRiskStable = "stable" // 稳健
	LedgerRiskLong   = "long"   // 长期
	LedgerRiskFixed  = "fixed"  // 固定
	LedgerRiskNone   = "none"   // 不标记
)

// 保险保单分类（有限枚举，明文存储仅用于展示与筛选）。
const (
	LedgerInsuranceAccident = "accident" // 意外
	LedgerInsuranceMedical  = "medical"  // 医疗
	LedgerInsuranceCritical = "critical" // 重疾
	LedgerInsuranceLife     = "life"     // 寿险
	LedgerInsuranceOther    = "other"    // 其他
)

// 保险缴费频率（有限枚举，用于折算每年保费）。
const (
	LedgerInsuranceYearly    = "yearly"    // 年度缴费
	LedgerInsuranceQuarterly = "quarterly" // 季度缴费
	LedgerInsuranceMonthly   = "monthly"   // 月度缴费
)

// LedgerInsurancePolicy 家庭保险保单。
//
// 隐私设计同账本条目：名称、保险公司、被保险人昵称、保额与缴费金额均为
// AES-256-GCM 密文，AAD 绑定 OwnerRef + RowUID + 字段名；Category 与
// Frequency 为有限枚举明文，仅用于展示与折算每年保费。
type LedgerInsurancePolicy struct {
	ID       uint64 `gorm:"primaryKey" json:"id"`
	OwnerRef string `gorm:"size:64;index:idx_ledger_insurance_owner,priority:1" json:"-"`
	RowUID   string `gorm:"size:32;index" json:"-"`
	// MemberID 指向本用户成员标签（可为空，表示「我」）；被保险人昵称以密文快照保存。
	MemberID       *uint64        `gorm:"index" json:"member_id"`
	Category       string         `gorm:"size:16" json:"category"`
	Frequency      string         `gorm:"size:16;default:yearly" json:"frequency"`
	NameCipher     []byte         `json:"-"`
	CompanyCipher  []byte         `json:"-"`
	InsuredCipher  []byte         `json:"-"`
	PremiumCipher  []byte         `json:"-"`
	CoverageCipher []byte         `json:"-"`
	KeyVersion     int            `gorm:"not null;default:1" json:"-"`
	Version        uint32         `gorm:"not null;default:1" json:"version"`
	RowMAC         []byte         `json:"-"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `gorm:"index:idx_ledger_insurance_owner,priority:2" json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`
}

// 币种：录入时保留原币种，计算与展示时统一按汇率折算为人民币。
const (
	LedgerCurrencyCNY = "CNY"
	LedgerCurrencyUSD = "USD"
	LedgerCurrencyHKD = "HKD"
	LedgerCurrencyEUR = "EUR"
	LedgerCurrencyJPY = "JPY"
)

// 资金流水方向（收益页数据源）。投入计入本金、转出冲减本金，
// 二者都不构成投资收益。
const (
	LedgerFlowIn  = "in"  // 资金投入
	LedgerFlowOut = "out" // 资金转出
)

// 注销申请状态。
const (
	LedgerDeletionPending   = "pending"
	LedgerDeletionCancelled = "cancelled"
	LedgerDeletionCompleted = "completed"
)

// LedgerValuation 组合市值手工校准记录（自动核算的兜底入口）。
//
// 正常收益由「交易 + 行情 + 现金」自动推算，本表只在行情缺失、场外基金
// 净值未确认或特殊资产无法取价时使用：写入某日市值后，该日曲线点以本表
// 为准并标记为「手工校准」。Reason 为明文原因枚举，仅用于展示。
//
// 每个业务日一条：同一用户同一天重复录入时覆盖。ValueDate 为明文业务日
// （YYYY-MM-DD），仅用于排序与图表 X 轴；市值金额仍是 AES-256-GCM 密文，
// AAD 绑定 OwnerRef + RowUID + 字段名，行 MAC 覆盖明文列与密文摘要。
type LedgerValuation struct {
	ID          uint64    `gorm:"primaryKey" json:"id"`
	OwnerRef    string    `gorm:"size:64;uniqueIndex:idx_ledger_valuation_owner_date,priority:1" json:"-"`
	RowUID      string    `gorm:"size:32" json:"-"`
	ValueDate   string    `gorm:"size:10;uniqueIndex:idx_ledger_valuation_owner_date,priority:2" json:"value_date"`
	Reason      string    `gorm:"size:16" json:"reason"`
	ValueCipher []byte    `json:"-"`
	KeyVersion  int       `gorm:"not null;default:1" json:"-"`
	RowMAC      []byte    `json:"-"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// LedgerCashFlow 资金投入 / 转出记录。
//
// 同一业务日允许多笔；方向为明文有限枚举，金额与备注为密文。
// 内部调仓（卖基金买股票）不属于资金进出，不应写入本表。
type LedgerCashFlow struct {
	ID           uint64 `gorm:"primaryKey" json:"id"`
	OwnerRef     string `gorm:"size:64;index:idx_ledger_cash_flow_owner_date,priority:1" json:"-"`
	RowUID       string `gorm:"size:32" json:"-"`
	FlowDate     string `gorm:"size:10;index:idx_ledger_cash_flow_owner_date,priority:2" json:"flow_date"`
	Direction    string `gorm:"size:8" json:"direction"`
	AmountCipher []byte `json:"-"`
	NoteCipher   []byte `json:"-"`
	// MemberID 指向本用户成员标签（可为空）；成员名以密文快照保存。
	MemberID     *uint64        `gorm:"index" json:"member_id"`
	MemberCipher []byte         `json:"-"`
	KeyVersion   int            `gorm:"not null;default:1" json:"-"`
	RowMAC       []byte         `json:"-"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}

// LedgerIsFlowDirection 判断是否为合法的资金流向枚举。
func LedgerIsFlowDirection(direction string) bool {
	return direction == LedgerFlowIn || direction == LedgerFlowOut
}

// LedgerConsentPolicyVersion 敏感个人信息处理告知版本；
// 版本升级后用户需重新同意（compliant 留痕）。
const LedgerConsentPolicyVersion = "ledger-consent-v1-2026-10"

// LedgerDeletionGraceDays 注销冷静期（天）：期间可撤销，到期执行密码学删除。
const LedgerDeletionGraceDays = 7

// LedgerItem 账本条目。
//
// 隐私设计：表内不含 user_id 等直接标识符，只存 HMAC 伪名 OwnerRef；
// 金额、名称、子类、备注、成员名均为 AES-256-GCM 密文，AAD 绑定
// OwnerRef + RowUID + 字段名，防止跨行/跨字段重放。Category 与时间戳
// 为明文枚举，仅用于索引与按月聚合（残余风险已在 PIA 中声明）。
type LedgerItem struct {
	ID       uint64 `gorm:"primaryKey" json:"id"`
	OwnerRef string `gorm:"size:64;index:idx_ledger_items_owner_category,priority:1;index:idx_ledger_items_owner_updated,priority:1" json:"-"`
	// RowUID 行级随机标识，参与 AAD 与行 MAC。
	RowUID   string `gorm:"size:32;index" json:"-"`
	Category string `gorm:"size:16;index:idx_ledger_items_owner_category,priority:2" json:"category"`

	NameCipher []byte `json:"-"`
	SubCipher  []byte `json:"-"`
	AmtCipher  []byte `json:"-"`
	NoteCipher []byte `json:"-"`
	MemCipher  []byte `json:"-"`

	// 非敏感展示字段：币种与资产类型为有限枚举，无标识性。
	Currency string `gorm:"size:8;default:CNY" json:"currency"`
	RiskType string `gorm:"size:16;default:none" json:"risk_type"`

	// MemberID 指向本用户成员标签（可为空）；成员名以密文快照保存，
	// 删除成员后历史条目仍可展示归属。
	MemberID *uint64 `gorm:"index" json:"member_id"`

	KeyVersion int    `gorm:"not null;default:1" json:"-"`
	Version    uint32 `gorm:"not null;default:1" json:"version"`
	RowMAC     []byte `json:"-"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `gorm:"index:idx_ledger_items_owner_updated,priority:2" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// LedgerMember 成员标签（仅昵称/角色，禁止填写真实姓名与证件信息）。
//
// Hidden 表示"不在家庭资产记账中显示该成员"：只影响总览与筛选里的成员入口，
// 成员本身与其名下条目都保留，避免切换显示状态时丢失数据。
// 列名取 hidden 而非 visible，是为了避开 GORM 对带 default 标签的布尔零值
// 直接跳过写入的问题（false 会被数据库默认值覆盖）。
// 该字段与加密、行 MAC 无关：它只是展示偏好，不承载敏感信息。
type LedgerMember struct {
	ID         uint64         `gorm:"primaryKey" json:"id"`
	OwnerRef   string         `gorm:"size:64;index:idx_ledger_members_owner,priority:1" json:"-"`
	RowUID     string         `gorm:"size:32;index" json:"-"`
	NameCipher []byte         `json:"-"`
	SortOrder  int            `gorm:"default:0" json:"sort_order"`
	Hidden     bool           `gorm:"not null;default:false" json:"-"`
	KeyVersion int            `gorm:"not null;default:1" json:"-"`
	RowMAC     []byte         `json:"-"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`
}

// LedgerKeyring 每用户密钥盐：DEK = HKDF(KEK, Salt)。
// 删除本行即"密码学删除"——所有密文永久不可解，即使备份仍在。
type LedgerKeyring struct {
	OwnerRef   string    `gorm:"size:64;primaryKey" json:"-"`
	Salt       []byte    `json:"-"`
	KeyVersion int       `gorm:"not null;default:1" json:"-"`
	CreatedAt  time.Time `json:"-"`
}

// LedgerSnapshot 月度快照：PayloadCipher 为加密后的
// {total_asset_cents,total_liability_cents,net_asset_cents,breakdown[]}。
type LedgerSnapshot struct {
	ID            uint64    `gorm:"primaryKey" json:"id"`
	OwnerRef      string    `gorm:"size:64;uniqueIndex:idx_ledger_snapshot_owner_period,priority:1" json:"-"`
	Period        string    `gorm:"size:7;uniqueIndex:idx_ledger_snapshot_owner_period,priority:2" json:"period"`
	PayloadCipher []byte    `json:"-"`
	KeyVersion    int       `gorm:"not null;default:1" json:"-"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// LedgerAuditLog 追加式审计日志：只记动作，不记金额与名称。
// Hash = SHA256(PrevHash || 事件字段)，PrevHash 指向上一条，
// 形成可检测篡改/截断的哈希链。
type LedgerAuditLog struct {
	ID         uint64    `gorm:"primaryKey" json:"id"`
	OwnerRef   string    `gorm:"size:64;index:idx_ledger_audit_owner,priority:1" json:"-"`
	Action     string    `gorm:"size:32" json:"action"`
	TargetType string    `gorm:"size:16" json:"target_type"`
	TargetID   string    `gorm:"size:64" json:"target_id"`
	TraceID    string    `gorm:"size:64" json:"trace_id"`
	PrevHash   string    `gorm:"size:64" json:"-"`
	Hash       string    `gorm:"size:64" json:"-"`
	CreatedAt  time.Time `gorm:"index:idx_ledger_audit_owner,priority:2" json:"created_at"`
}

// LedgerAuditHead 审计链头：按 OwnerRef 记录最后一条哈希，
// 追加时以乐观重试保证并发下链不分裂。
type LedgerAuditHead struct {
	OwnerRef  string    `gorm:"size:64;primaryKey" json:"-"`
	LastHash  string    `gorm:"size:64" json:"-"`
	LastID    uint64    `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// LedgerConsent 敏感个人信息处理单独同意留痕（IP 只存加盐哈希）。
type LedgerConsent struct {
	ID            uint64    `gorm:"primaryKey" json:"id"`
	OwnerRef      string    `gorm:"size:64;uniqueIndex:idx_ledger_consent_owner_version,priority:1" json:"-"`
	PolicyVersion string    `gorm:"size:64;uniqueIndex:idx_ledger_consent_owner_version,priority:2" json:"policy_version"`
	IPHash        string    `gorm:"size:64" json:"-"`
	ConsentedAt   time.Time `json:"consented_at"`
}

// LedgerDeletionRequest 注销申请（7 天冷静期，到期执行密码学删除）。
type LedgerDeletionRequest struct {
	ID           uint64    `gorm:"primaryKey" json:"id"`
	OwnerRef     string    `gorm:"size:64;uniqueIndex" json:"-"`
	Status       string    `gorm:"size:16;index" json:"status"`
	RequestedAt  time.Time `json:"requested_at"`
	ExecuteAfter time.Time `gorm:"index" json:"execute_after"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// LedgerSubTypeMeta 子类元数据（前后端单一真源，经 /meta 下发）。
type LedgerSubTypeMeta struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Icon  string `json:"icon"` // lucide 图标名，前端按名映射
	// IsFixed 参与"排除固定资产"的计算口径。
	IsFixed bool `json:"is_fixed"`
}

// LedgerCategoryMeta 分类元数据。
type LedgerCategoryMeta struct {
	Key      string              `json:"key"`
	Label    string              `json:"label"`
	Kind     string              `json:"kind"` // asset / liability
	Color    string              `json:"color"`
	SubTypes []LedgerSubTypeMeta `json:"sub_types"`
	// Description 分类口径说明：更新流程里的「什么是{分类}」与子类弹层顶部文案，
	// 与标签一样由服务端下发，避免前后端各写一份口径。
	Description string `json:"description"`
}

// LedgerRiskMeta 资产类型元数据。
type LedgerRiskMeta struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// LedgerInsuranceCategoryMeta 保险分类元数据。
type LedgerInsuranceCategoryMeta struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// LedgerInsuranceFrequencyMeta 缴费频率元数据（Months 为每年缴费次数）。
type LedgerInsuranceFrequencyMeta struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Months int    `json:"months"`
}

// LedgerInsuranceMeta 保单分类与缴费频率枚举。
type LedgerInsuranceMeta struct {
	Categories  []LedgerInsuranceCategoryMeta  `json:"categories"`
	Frequencies []LedgerInsuranceFrequencyMeta `json:"frequencies"`
}

// LedgerCurrencyMeta 币种元数据。
type LedgerCurrencyMeta struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Symbol string `json:"symbol"`
}

// LedgerMeta 账本枚举元数据。
type LedgerMeta struct {
	Categories []LedgerCategoryMeta `json:"categories"`
	// Cashflow 年度现金流的频率、收入/支出子类与支出类型枚举。
	Cashflow             *CashflowMeta        `json:"cashflow,omitempty"`
	RiskTypes            []LedgerRiskMeta     `json:"risk_types"`
	Currencies           []LedgerCurrencyMeta `json:"currencies"`
	Insurance            *LedgerInsuranceMeta `json:"insurance,omitempty"`
	ConsentPolicyVersion string               `json:"consent_policy_version"`
	ConsentRequired      bool                 `json:"consent_required"`
}

// LedgerCategories 返回分类与子类的唯一真源。
func LedgerCategories() []LedgerCategoryMeta {
	return []LedgerCategoryMeta{
		{
			Key: LedgerCategoryLiquid, Label: "流动资金", Kind: "asset", Color: "#E9A66B",
			Description: "可随用随取、即时变现的钱；大额存单、定期存单、基金、股票等流动性更低的资产推荐记入投资理财。",
			SubTypes: []LedgerSubTypeMeta{
				{Key: "bank_current", Label: "银行活期", Icon: "Landmark"},
				{Key: "bank_deposit", Label: "银行定期", Icon: "PiggyBank"},
				{Key: "cash", Label: "现金", Icon: "Wallet"},
				{Key: "wallet_app", Label: "支付宝/微信", Icon: "Smartphone"},
				{Key: "money_fund", Label: "货币基金", Icon: "Coins"},
				{Key: "liquid_custom", Label: "自定义流动资金", Icon: "CircleEllipsis"},
			},
		},
		{
			Key: LedgerCategoryFixed, Label: "固定资产", Kind: "asset", Color: "#9DBCC4",
			Description: "用于投资或自用的、流动性低的实物类资产。",
			SubTypes: []LedgerSubTypeMeta{
				{Key: "house_self", Label: "房产（自住）", Icon: "House", IsFixed: true},
				{Key: "house_invest", Label: "房产（投资）", Icon: "Building2", IsFixed: true},
				{Key: "car", Label: "汽车", Icon: "Car", IsFixed: true},
				{Key: "parking", Label: "车位", Icon: "MapPin", IsFixed: true},
				{Key: "jewelry", Label: "金银珠宝", Icon: "Gem", IsFixed: true},
				{Key: "collectible", Label: "收藏品", Icon: "Palette", IsFixed: true},
				{Key: "fixed_custom", Label: "自定义固定资产", Icon: "CircleEllipsis", IsFixed: true},
			},
		},
		{
			Key: LedgerCategoryInvestment, Label: "投资理财", Kind: "asset", Color: "#A9A3D4",
			Description: "投资于金融产品、追求保值增值的钱；房产、收藏品等实物类投资资产推荐记入固定资产。",
			SubTypes: []LedgerSubTypeMeta{
				{Key: "fund", Label: "基金", Icon: "LineChart"},
				{Key: "stock", Label: "股票", Icon: "TrendingUp"},
				{Key: "bond", Label: "债券", Icon: "Receipt"},
				{Key: "insurance", Label: "保险", Icon: "Shield"},
				{Key: "pension", Label: "养老金", Icon: "PiggyBank"},
				{Key: "account_cash", Label: "账户现金", Icon: "Wallet"},
				{Key: "investment_custom", Label: "自定义投资理财", Icon: "CircleEllipsis"},
			},
		},
		{
			Key: LedgerCategoryReceivable, Label: "应收款", Kind: "asset", Color: "#63C6A5",
			Description: "家庭资产中应收未收的款项，如借给他人的钱、为他人垫付的资金。",
			SubTypes: []LedgerSubTypeMeta{
				{Key: "loan_out", Label: "借出款", Icon: "HandCoins"},
				{Key: "other_receivable", Label: "其他应收", Icon: "FileText"},
				{Key: "receivable_custom", Label: "自定义应收款", Icon: "CircleEllipsis"},
			},
		},
		{
			Key: LedgerCategoryLiability, Label: "负债", Kind: "liability", Color: "#B9B4C7",
			Description: "家庭需要偿还的债务与欠款，如信用卡账单、房屋贷款、汽车贷款等。",
			SubTypes: []LedgerSubTypeMeta{
				{Key: "mortgage", Label: "房屋贷款", Icon: "Landmark"},
				{Key: "car_loan", Label: "车贷", Icon: "Car"},
				{Key: "credit_card", Label: "信用卡", Icon: "CreditCard"},
				{Key: "consumer_loan", Label: "消费贷", Icon: "Banknote"},
				{Key: "other_liability", Label: "其他负债", Icon: "FileText"},
				{Key: "liability_custom", Label: "自定义负债", Icon: "CircleEllipsis"},
			},
		},
	}
}

// LedgerRiskTypes 返回资产类型枚举（用于标记资产类别与四笔钱说明）。
func LedgerRiskTypes() []LedgerRiskMeta {
	return []LedgerRiskMeta{
		{Key: LedgerRiskCash, Label: "活钱", Description: "随时可用的钱，包括日常花销和紧急备用金"},
		{Key: LedgerRiskStable, Label: "稳健", Description: "未来 1-3 年内要用到的钱，或追求稳健增值的资金"},
		{Key: LedgerRiskLong, Label: "长期", Description: "5 年以上不用的闲钱，用于长期投资获取更高收益"},
		{Key: LedgerRiskFixed, Label: "固定", Description: "长期持有、不以短期变现为目的的资产，如自住房产、车辆等"},
		{Key: LedgerRiskNone, Label: "不标记", Description: "不属于上述资产类型的资产或负债无需标记"},
	}
}

// LedgerInsuranceEnums 返回保险分类与缴费频率枚举。
func LedgerInsuranceEnums() *LedgerInsuranceMeta {
	return &LedgerInsuranceMeta{
		Categories: []LedgerInsuranceCategoryMeta{
			{Key: LedgerInsuranceAccident, Label: "意外"},
			{Key: LedgerInsuranceMedical, Label: "医疗"},
			{Key: LedgerInsuranceCritical, Label: "重疾"},
			{Key: LedgerInsuranceLife, Label: "寿险"},
			{Key: LedgerInsuranceOther, Label: "其他"},
		},
		Frequencies: []LedgerInsuranceFrequencyMeta{
			{Key: LedgerInsuranceYearly, Label: "年度缴费", Months: 1},
			{Key: LedgerInsuranceQuarterly, Label: "季度缴费", Months: 4},
			{Key: LedgerInsuranceMonthly, Label: "月度缴费", Months: 12},
		},
	}
}

// LedgerInsuranceCategoryValid 判断保险分类枚举是否合法。
func LedgerInsuranceCategoryValid(key string) bool {
	for _, c := range LedgerInsuranceEnums().Categories {
		if c.Key == key {
			return true
		}
	}
	return false
}

// LedgerInsuranceCategoryLabel 返回保险分类中文名（未知返回原值）。
func LedgerInsuranceCategoryLabel(key string) string {
	for _, c := range LedgerInsuranceEnums().Categories {
		if c.Key == key {
			return c.Label
		}
	}
	return key
}

// LedgerInsuranceFrequencyValid 判断缴费频率枚举是否合法。
func LedgerInsuranceFrequencyValid(key string) bool {
	for _, f := range LedgerInsuranceEnums().Frequencies {
		if f.Key == key {
			return true
		}
	}
	return false
}

// LedgerInsuranceFrequencyLabel 返回缴费频率中文名（未知返回原值）。
func LedgerInsuranceFrequencyLabel(key string) string {
	for _, f := range LedgerInsuranceEnums().Frequencies {
		if f.Key == key {
			return f.Label
		}
	}
	return key
}

// LedgerInsuranceFrequencyMonths 返回每年缴费次数；未知频率返回 0。
func LedgerInsuranceFrequencyMonths(key string) int {
	for _, f := range LedgerInsuranceEnums().Frequencies {
		if f.Key == key {
			return f.Months
		}
	}
	return 0
}

// LedgerCurrencies 返回币种枚举（仅标注，不换算）。
func LedgerCurrencies() []LedgerCurrencyMeta {
	return []LedgerCurrencyMeta{
		{Key: LedgerCurrencyCNY, Label: "人民币", Symbol: "¥"},
		{Key: LedgerCurrencyUSD, Label: "美元", Symbol: "$"},
		{Key: LedgerCurrencyHKD, Label: "港币", Symbol: "HK$"},
		{Key: LedgerCurrencyEUR, Label: "欧元", Symbol: "€"},
		{Key: LedgerCurrencyJPY, Label: "日元", Symbol: "¥"},
	}
}

// LedgerCategoryLabel 返回分类中文名（未知返回原值）。
func LedgerCategoryLabel(key string) string {
	for _, c := range LedgerCategories() {
		if c.Key == key {
			return c.Label
		}
	}
	return key
}

// LedgerSubTypeLabel 返回子类中文名（未知返回原值）。
func LedgerSubTypeLabel(key string) string {
	for _, c := range LedgerCategories() {
		for _, s := range c.SubTypes {
			if s.Key == key {
				return s.Label
			}
		}
	}
	return key
}

// LedgerSubTypeBelongsTo 判断子类是否属于指定分类。
func LedgerSubTypeBelongsTo(category, subType string) bool {
	for _, c := range LedgerCategories() {
		if c.Key != category {
			continue
		}
		for _, s := range c.SubTypes {
			if s.Key == subType {
				return true
			}
		}
	}
	return false
}

// LedgerIsLiability 判断分类是否属于负债。
func LedgerIsLiability(category string) bool {
	return category == LedgerCategoryLiability
}

// 快照明细按资产类型分桶：活钱 / 稳健 / 长期 / 固定 / 其他（未标记资产）/ 负债。
const LedgerSnapshotOther = "other"

// LedgerSnapshotCategoryValid 判断快照明细键是否合法（新分桶键或旧分类键，兼容历史导出）。
func LedgerSnapshotCategoryValid(key string) bool {
	switch key {
	case LedgerRiskCash, LedgerRiskStable, LedgerRiskLong, LedgerRiskFixed, LedgerSnapshotOther, LedgerCategoryLiability:
		return true
	}
	for _, c := range LedgerCategories() {
		if c.Key == key {
			return true
		}
	}
	return false
}

// LedgerSnapshotCategoryLabel 返回快照明细键的中文名（未知返回原值）。
func LedgerSnapshotCategoryLabel(key string) string {
	switch key {
	case LedgerRiskCash:
		return "活钱"
	case LedgerRiskStable:
		return "稳健"
	case LedgerRiskLong:
		return "长期"
	case LedgerRiskFixed:
		return "固定"
	case LedgerSnapshotOther:
		return "其他"
	}
	return LedgerCategoryLabel(key)
}

// LedgerPeriod 把时间格式化为快照周期（YYYY-MM）。
func LedgerPeriod(t time.Time) string {
	return t.Format("2006-01")
}
