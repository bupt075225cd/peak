package domain

import (
	"time"

	"gorm.io/gorm"
)

// 年度现金流口径。
//
// 预算项按「每期金额 × 频率」折算为年度金额，不生成逐月流水；
// 月度追踪按项目记录：收入每个项目每月一条（可修正），支出可逐笔记录。
const (
	CashflowDirectionIncome  = "income"  // 收入
	CashflowDirectionExpense = "expense" // 支出

	CashflowFrequencyYearly    = "yearly"    // 每年
	CashflowFrequencyQuarterly = "quarterly" // 每季
	CashflowFrequencyMonthly   = "monthly"   // 每月

	CashflowExpenseTypeStable   = "stable"   // 稳定支出
	CashflowExpenseTypeFlexible = "flexible" // 弹性支出
	CashflowExpenseTypeOther    = "other"    // 其他支出

	// 收入子类。
	CashflowKindSalary       = "salary"        // 工资酬劳
	CashflowKindHousingFund  = "housing_fund"  // 提取公积金
	CashflowKindBonus        = "bonus"         // 奖金
	CashflowKindRentIncome   = "rent_income"   // 收租
	CashflowKindCustomIncome = "custom_income" // 自定义收入

	// 支出子类。
	CashflowKindPropertyFee   = "property_fee"   // 物业费
	CashflowKindCommunication = "communication"  // 通信费
	CashflowKindElectricity   = "electricity"    // 电费
	CashflowKindParkingFee    = "parking_fee"    // 停车费
	CashflowKindGas           = "gas"            // 燃气费
	CashflowKindWater         = "water"          // 水费
	CashflowKindTuition       = "tuition"        // 学费
	CashflowKindMiscTuition   = "misc_tuition"   // 学杂费
	CashflowKindMortgage      = "mortgage"       // 房贷
	CashflowKindInsurance     = "insurance"      // 保费
	CashflowKindCustomExpense = "custom_expense" // 自定义支出
)

// LedgerCashflowItem 年度现金流预算项。
//
// 名称与每期金额为密文；方向、子类、频率、支出类型与被动收入标记为明文，
// 仅用于聚合、排序与指标计算。年度金额由金额 × 频率倍数派生，不落库。
type LedgerCashflowItem struct {
	ID       uint64 `gorm:"primaryKey" json:"id"`
	OwnerRef string `gorm:"size:64;index" json:"-"`
	RowUID   string `gorm:"size:32;index" json:"-"`
	// Year 预算所属年度（YYYY）；预算与追踪按年度隔离。
	Year string `gorm:"size:4;index" json:"year"`

	Direction   string `gorm:"size:8;index" json:"direction"`
	Kind        string `gorm:"size:32" json:"kind"`
	Frequency   string `gorm:"size:16" json:"frequency"`
	ExpenseType string `gorm:"size:16" json:"expense_type"`
	// IsPassive 仅对收入有意义：被动收入（收租、可选的自定义收入）参与财务自由度。
	IsPassive bool `gorm:"not null;default:false" json:"is_passive"`
	SortOrder int  `gorm:"not null;default:0" json:"sort_order"`

	NameCipher   []byte `json:"-"`
	AmountCipher []byte `json:"-"`

	KeyVersion int    `gorm:"not null;default:1" json:"-"`
	Version    uint32 `gorm:"not null;default:1" json:"version"`
	RowMAC     []byte `json:"-"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// LedgerCashflowEntry 预算项在某月的实际收支记录。
//
// 收入：每个项目每月至多一条，可在收入追踪里修正金额；
// 支出：每次记录一条，允许同一项目同一月有多笔（带备注与记录日期）。
type LedgerCashflowEntry struct {
	ID       uint64 `gorm:"primaryKey" json:"id"`
	OwnerRef string `gorm:"size:64;index:idx_cashflow_entry_owner_item,priority:1" json:"-"`
	ItemID   uint64 `gorm:"index:idx_cashflow_entry_owner_item,priority:2" json:"item_id"`
	RowUID   string `gorm:"size:32;index" json:"-"`
	// Direction 冗余自预算项，便于按方向聚合月收入/支出。
	Direction string `gorm:"size:8" json:"direction"`
	Month     string `gorm:"size:7;index" json:"month"`

	AmountCipher []byte `json:"-"`
	NoteCipher   []byte `json:"-"`

	KeyVersion int    `gorm:"not null;default:1" json:"-"`
	Version    uint32 `gorm:"not null;default:1" json:"version"`
	RowMAC     []byte `json:"-"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// LedgerCashflowAutoRecord 月度追踪记录的自动生成标记。
//
// 每个预算项每月只自动生成一次；用户删除该月记录后标记仍保留，
// 避免下次打开页面时重新生成。标记不参与金额聚合，与记录分表存储。
type LedgerCashflowAutoRecord struct {
	ID       uint64 `gorm:"primaryKey" json:"id"`
	OwnerRef string `gorm:"size:64;uniqueIndex:idx_cashflow_auto_owner_item_month,priority:1" json:"-"`
	ItemID   uint64 `gorm:"uniqueIndex:idx_cashflow_auto_owner_item_month,priority:2" json:"item_id"`
	Month    string `gorm:"size:7;uniqueIndex:idx_cashflow_auto_owner_item_month,priority:3" json:"month"`

	CreatedAt time.Time `json:"created_at"`
}

// CashflowFrequencyMeta 频率元数据；Months 为该频率每年发生次数。
type CashflowFrequencyMeta struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Months int    `json:"months"`
}

// CashflowKindMeta 收入/支出子类元数据。
type CashflowKindMeta struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Icon  string `json:"icon"`
	// DefaultFrequency 新建该子类项目时的默认频率。
	DefaultFrequency string `json:"default_frequency"`
	// DefaultExpenseType 支出子类的默认类型；收入为空。
	DefaultExpenseType string `json:"default_expense_type"`
	// AllowsPassive 自定义收入允许用户选择“计入被动收入”。
	AllowsPassive bool `json:"allows_passive"`
	// DefaultPassive 预置收入子类是否默认计入被动收入（收租为 true）。
	DefaultPassive bool `json:"default_passive"`
}

// CashflowExpenseTypeMeta 支出类型元数据。
type CashflowExpenseTypeMeta struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// CashflowMeta 现金流枚举与预置项的唯一真源。
type CashflowMeta struct {
	Frequencies  []CashflowFrequencyMeta   `json:"frequencies"`
	IncomeKinds  []CashflowKindMeta        `json:"income_kinds"`
	ExpenseKinds []CashflowKindMeta        `json:"expense_kinds"`
	ExpenseTypes []CashflowExpenseTypeMeta `json:"expense_types"`
}

// LedgerCashflowMeta 返回前端设置页所需的全部枚举与默认值。
func LedgerCashflowMeta() *CashflowMeta {
	return &CashflowMeta{
		Frequencies: []CashflowFrequencyMeta{
			{Key: CashflowFrequencyYearly, Label: "每年", Months: 1},
			{Key: CashflowFrequencyQuarterly, Label: "每季", Months: 4},
			{Key: CashflowFrequencyMonthly, Label: "每月", Months: 12},
		},
		IncomeKinds: []CashflowKindMeta{
			{Key: CashflowKindSalary, Label: "工资酬劳", Icon: "💳", DefaultFrequency: CashflowFrequencyYearly},
			{Key: CashflowKindHousingFund, Label: "提取公积金", Icon: "🏦", DefaultFrequency: CashflowFrequencyMonthly},
			{Key: CashflowKindBonus, Label: "奖金", Icon: "💰", DefaultFrequency: CashflowFrequencyYearly},
			{Key: CashflowKindRentIncome, Label: "收租", Icon: "🏠", DefaultFrequency: CashflowFrequencyMonthly, DefaultPassive: true},
			{Key: CashflowKindCustomIncome, Label: "自定义收入", Icon: "➕", DefaultFrequency: CashflowFrequencyMonthly, AllowsPassive: true},
		},
		ExpenseKinds: []CashflowKindMeta{
			{Key: CashflowKindPropertyFee, Label: "物业费", Icon: "🏢", DefaultFrequency: CashflowFrequencyMonthly, DefaultExpenseType: CashflowExpenseTypeStable},
			{Key: CashflowKindCommunication, Label: "通信费", Icon: "📱", DefaultFrequency: CashflowFrequencyMonthly, DefaultExpenseType: CashflowExpenseTypeStable},
			{Key: CashflowKindElectricity, Label: "电费", Icon: "⚡", DefaultFrequency: CashflowFrequencyMonthly, DefaultExpenseType: CashflowExpenseTypeStable},
			{Key: CashflowKindParkingFee, Label: "停车费", Icon: "🅿️", DefaultFrequency: CashflowFrequencyMonthly, DefaultExpenseType: CashflowExpenseTypeStable},
			{Key: CashflowKindGas, Label: "燃气费", Icon: "🔥", DefaultFrequency: CashflowFrequencyMonthly, DefaultExpenseType: CashflowExpenseTypeStable},
			{Key: CashflowKindWater, Label: "水费", Icon: "💧", DefaultFrequency: CashflowFrequencyMonthly, DefaultExpenseType: CashflowExpenseTypeStable},
			{Key: CashflowKindTuition, Label: "学费", Icon: "🎓", DefaultFrequency: CashflowFrequencyYearly, DefaultExpenseType: CashflowExpenseTypeStable},
			{Key: CashflowKindMiscTuition, Label: "学杂费", Icon: "📚", DefaultFrequency: CashflowFrequencyYearly, DefaultExpenseType: CashflowExpenseTypeStable},
			{Key: CashflowKindMortgage, Label: "房贷", Icon: "🏠", DefaultFrequency: CashflowFrequencyMonthly, DefaultExpenseType: CashflowExpenseTypeStable},
			{Key: CashflowKindInsurance, Label: "保费", Icon: "🛡️", DefaultFrequency: CashflowFrequencyYearly, DefaultExpenseType: CashflowExpenseTypeStable},
			{Key: CashflowKindCustomExpense, Label: "自定义支出", Icon: "➕", DefaultFrequency: CashflowFrequencyMonthly, DefaultExpenseType: CashflowExpenseTypeFlexible},
		},
		ExpenseTypes: []CashflowExpenseTypeMeta{
			{Key: CashflowExpenseTypeStable, Label: "稳定支出", Description: "通常固定不变或者需要刚性支付的费用，如房贷、物业、生活缴费等。"},
			{Key: CashflowExpenseTypeFlexible, Label: "弹性支出", Description: "可以压缩、延后或取消的支出，如娱乐、购物与出行。"},
			{Key: CashflowExpenseTypeOther, Label: "其他支出", Description: "偶发或难以归类的支出。"},
		},
	}
}

// CashflowKindMetaByKey 按方向与子类 key 查找元数据。
func CashflowKindMetaByKey(direction, key string) *CashflowKindMeta {
	meta := LedgerCashflowMeta()
	list := meta.IncomeKinds
	if direction == CashflowDirectionExpense {
		list = meta.ExpenseKinds
	}
	for i := range list {
		if list[i].Key == key {
			return &list[i]
		}
	}
	return nil
}

// CashflowKindLabel 返回子类中文名（未知返回原值）。
func CashflowKindLabel(key string) string {
	for _, list := range [][]CashflowKindMeta{LedgerCashflowMeta().IncomeKinds, LedgerCashflowMeta().ExpenseKinds} {
		for _, item := range list {
			if item.Key == key {
				return item.Label
			}
		}
	}
	return key
}

// CashflowFrequencyMonths 返回该频率每年发生的次数；未知返回 0。
func CashflowFrequencyMonths(frequency string) int {
	for _, item := range LedgerCashflowMeta().Frequencies {
		if item.Key == frequency {
			return item.Months
		}
	}
	return 0
}

// CashflowAnnualCents 把每期金额折算为年度金额。
func CashflowAnnualCents(amountCents int64, frequency string) int64 {
	return amountCents * int64(CashflowFrequencyMonths(frequency))
}
