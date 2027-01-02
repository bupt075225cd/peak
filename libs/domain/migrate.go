package domain

import "gorm.io/gorm"

// Migrate 执行 GORM 自动迁移，创建/更新所有核心表，
// 并幂等播种应用注册表默认记录（仅表为空时写入）。
func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&User{},
		&Question{},
		&Mistake{},
		&Image{},
		&Category{},
		&QuestionCategory{},
		&RecognitionTask{},
		&Poem{},
		&AppClient{},
		// 家庭资产账本：密文业务表 + 每用户密钥盐 + 审计链 + 同意/注销留痕。
		&LedgerKeyring{},
		&LedgerItem{},
		&LedgerMember{},
		&LedgerSnapshot{},
		// 家庭保险保单（四笔钱配置中的保险保障）。
		&LedgerInsurancePolicy{},
		// 收益页数据源：组合市值手工校准 + 资金投入/转出流水。
		&LedgerValuation{},
		&LedgerCashFlow{},
		// 年度现金流：预算项 + 项目级月度实际记录 + 自动生成标记。
		&LedgerCashflowItem{},
		&LedgerCashflowEntry{},
		&LedgerCashflowAutoRecord{},
		// 自动化资产核算：公共资产字典与行情缓存（明文），
		// 用户资产库、交易流水、期初现金、现金调整（密文）。
		&MarketSymbol{},
		&MarketQuote{},
		&LedgerPortfolioAsset{},
		&LedgerTrade{},
		&LedgerCashAccount{},
		&LedgerCashAdjustment{},
		&LedgerShareAdjustment{},
		// 外币兑人民币汇率历史（公开数据，明文）。
		&LedgerFxRate{},
		&LedgerAuditLog{},
		&LedgerAuditHead{},
		&LedgerConsent{},
		&LedgerDeletionRequest{},
	); err != nil {
		return err
	}
	if err := dropLegacyTables(db); err != nil {
		return err
	}
	return seedAppClients(db)
}

// legacyTables 已下线的历史表：代码不再读写，迁移时直接清理。
var legacyTables = []string{
	// 旧版月度汇总（按方向记总额），已被项目级 LedgerCashflowEntry 取代。
	"ledger_cashflow_months",
}

// dropLegacyTables 幂等删除已下线的历史表，避免留下无人读写的孤儿数据。
func dropLegacyTables(db *gorm.DB) error {
	for _, table := range legacyTables {
		if !db.Migrator().HasTable(table) {
			continue
		}
		if err := db.Migrator().DropTable(table); err != nil {
			return err
		}
	}
	return nil
}

// seedAppClients 应用注册表幂等播种：表为空时写入默认应用，
// 已有记录（含被删除的）则不覆盖，便于运维按环境增删。
func seedAppClients(db *gorm.DB) error {
	var count int64
	if err := db.Model(&AppClient{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return db.Create(&DefaultAppClients).Error
}
