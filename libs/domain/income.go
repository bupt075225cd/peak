package domain

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

// 年度收支（家庭利润表）口径。
//
// 只区分「固定支出 / 固定收入」两大类：固定支出指每月或每年稳定发生的
// 刚性支出，固定收入指可预期的经常性收入。浮动消费与一次性收入不在本表
// 统计范围内，避免把偶发大额收支混进比率指标。
const (
	LedgerIncomeCategoryFixedExpense = "fixed_expense" // 固定支出
	LedgerIncomeCategoryFixedIncome  = "fixed_income"  // 固定收入

	LedgerIncomeDirectionExpense = "expense" // 支出
	LedgerIncomeDirectionIncome  = "income"  // 收入
)

// LedgerIncomeEntry 年度收支流水。
//
// 隐私设计与账本条目一致：OwnerRef 为 HMAC 伪名；金额、子类、备注为
// AES-256-GCM 密文，AAD 绑定 OwnerRef + RowUID + 字段名；行 MAC 覆盖
// 明文列（年度、日期、方向、分类）与密文摘要。年度与方向为明文枚举，
// 仅用于按年索引与聚合。
type LedgerIncomeEntry struct {
	ID       uint64 `gorm:"primaryKey" json:"id"`
	OwnerRef string `gorm:"size:64;index:idx_ledger_income_owner_year,priority:1" json:"-"`
	RowUID   string `gorm:"size:32;index" json:"-"`
	// Year 由 OccurDate 派生（YYYY），单独存储以便跨方言按年过滤。
	Year      string `gorm:"size:4;index:idx_ledger_income_owner_year,priority:2" json:"year"`
	OccurDate string `gorm:"size:10;index" json:"occur_date"`
	Direction string `gorm:"size:8" json:"direction"`
	Category  string `gorm:"size:16" json:"category"`

	SubCipher  []byte `json:"-"`
	AmtCipher  []byte `json:"-"`
	NoteCipher []byte `json:"-"`

	KeyVersion int    `gorm:"not null;default:1" json:"-"`
	Version    uint32 `gorm:"not null;default:1" json:"version"`
	RowMAC     []byte `json:"-"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// LedgerIncomeSubTypeMeta 收支子类元数据。
type LedgerIncomeSubTypeMeta struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// IsPassive 标记被动收入（利息、分红、租金等），用于财务自由度。
	IsPassive bool `json:"is_passive"`
}

// LedgerIncomeCategoryMeta 收支大类元数据。
type LedgerIncomeCategoryMeta struct {
	Key         string                    `json:"key"`
	Label       string                    `json:"label"`
	Direction   string                    `json:"direction"`
	Color       string                    `json:"color"`
	Description string                    `json:"description"`
	SubTypes    []LedgerIncomeSubTypeMeta `json:"sub_types"`
}

// LedgerIncomeCategories 返回收支分类与子类的唯一真源。
//
// 房贷、房租等按「支付」记入固定支出；租金收入、利息、分红按「收到」
// 记入固定收入并标记为被动收入。公积金作为单位与个人共同缴存的经常性
// 收入记入固定收入，但不属于被动收入。
func LedgerIncomeCategories() []LedgerIncomeCategoryMeta {
	return []LedgerIncomeCategoryMeta{
		{
			Key: LedgerIncomeCategoryFixedExpense, Label: "固定支出", Direction: LedgerIncomeDirectionExpense,
			Color:       "#E9A66B",
			Description: "每月或每年稳定发生的刚性支出，如房贷、物业费、水电燃气与学费。",
			SubTypes: []LedgerIncomeSubTypeMeta{
				{Key: "property_fee", Label: "物业费"},
				{Key: "communication", Label: "通信费"},
				{Key: "electricity", Label: "电费"},
				{Key: "parking_fee", Label: "停车费"},
				{Key: "gas", Label: "燃气费"},
				{Key: "water", Label: "水费"},
				{Key: "mortgage", Label: "房贷"},
				{Key: "insurance", Label: "保险"},
				{Key: "tuition", Label: "学费"},
				{Key: "misc_tuition", Label: "学杂费"},
				{Key: "rent", Label: "房租"},
				{Key: "other_fixed_expense", Label: "其他固定支出"},
			},
		},
		{
			Key: LedgerIncomeCategoryFixedIncome, Label: "固定收入", Direction: LedgerIncomeDirectionIncome,
			Color:       "#63C6A5",
			Description: "可预期的经常性收入；利息、分红、租金等标记为被动收入，用于计算财务自由度。",
			SubTypes: []LedgerIncomeSubTypeMeta{
				{Key: "salary", Label: "工资"},
				{Key: "housing_fund", Label: "公积金"},
				{Key: "pension", Label: "养老金"},
				{Key: "rent_income", Label: "租金收入", IsPassive: true},
				{Key: "interest", Label: "利息", IsPassive: true},
				{Key: "dividend", Label: "分红", IsPassive: true},
				{Key: "other_fixed_income", Label: "其他固定收入"},
			},
		},
	}
}

// LedgerIncomeCategoryLabel 返回收支大类中文名（未知返回原值）。
func LedgerIncomeCategoryLabel(key string) string {
	for _, c := range LedgerIncomeCategories() {
		if c.Key == key {
			return c.Label
		}
	}
	return key
}

// LedgerIncomeSubTypeLabel 返回收支子类中文名（未知返回原值）。
func LedgerIncomeSubTypeLabel(key string) string {
	for _, c := range LedgerIncomeCategories() {
		for _, s := range c.SubTypes {
			if s.Key == key {
				return s.Label
			}
		}
	}
	return key
}

// LedgerIncomeSubTypeBelongsTo 判断子类是否属于指定收支大类。
func LedgerIncomeSubTypeBelongsTo(category, subType string) bool {
	for _, c := range LedgerIncomeCategories() {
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

// LedgerIncomeDirectionForCategory 返回大类对应的收支方向。
func LedgerIncomeDirectionForCategory(category string) string {
	for _, c := range LedgerIncomeCategories() {
		if c.Key == category {
			return c.Direction
		}
	}
	return ""
}

// LedgerIncomeSubTypeIsPassive 判断子类是否属于被动收入。
func LedgerIncomeSubTypeIsPassive(category, subType string) bool {
	for _, c := range LedgerIncomeCategories() {
		if c.Key != category {
			continue
		}
		for _, s := range c.SubTypes {
			if s.Key == subType {
				return s.IsPassive
			}
		}
	}
	return false
}

// LedgerIncomeYear 从 YYYY-MM-DD 中取年度；格式不合法返回空串。
func LedgerIncomeYear(date string) string {
	if len(date) != 10 || date[4] != '-' || date[7] != '-' {
		return ""
	}
	return strings.TrimSpace(date[:4])
}
