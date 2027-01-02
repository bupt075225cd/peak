package repository

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"peak/libs/domain"
)

// ── 公共资产字典与行情 ────────────────────────────────────

// SearchSymbols 按代码或名称模糊搜索资产字典（仅公开数据）。
func (r *Repository) SearchSymbols(ctx context.Context, keyword string, limit int) ([]domain.MarketSymbol, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	keyword = strings.TrimSpace(keyword)
	q := r.db.WithContext(ctx).Model(&domain.MarketSymbol{})
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Where("symbol LIKE ? OR name LIKE ?", like, like)
	}
	var rows []domain.MarketSymbol
	err := q.Order("symbol ASC").Limit(limit).Find(&rows).Error
	return rows, err
}

// GetSymbol 按代码读取资产字典。
func (r *Repository) GetSymbol(ctx context.Context, symbol string) (*domain.MarketSymbol, error) {
	var row domain.MarketSymbol
	err := r.db.WithContext(ctx).Where("symbol = ?", symbol).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ListSymbols 批量读取资产字典（避免逐条查询）。
func (r *Repository) ListSymbols(ctx context.Context, symbols []string) ([]domain.MarketSymbol, error) {
	if len(symbols) == 0 {
		return nil, nil
	}
	var rows []domain.MarketSymbol
	err := r.db.WithContext(ctx).Where("symbol IN ?", symbols).Find(&rows).Error
	return rows, err
}

// UpsertSymbols 幂等写入资产字典（检索结果缓存与手工维护共用）。
func (r *Repository) UpsertSymbols(ctx context.Context, rows []domain.MarketSymbol) error {
	if len(rows) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "symbol"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "kind", "market", "currency", "updated_at"}),
	}).Create(&rows).Error
}

// ListQuotes 读取指定标的在 [from, to] 区间的行情，按日期升序。
func (r *Repository) ListQuotes(ctx context.Context, symbols []string, from, to string) ([]domain.MarketQuote, error) {
	if len(symbols) == 0 {
		return nil, nil
	}
	var rows []domain.MarketQuote
	err := r.db.WithContext(ctx).
		Where("symbol IN ? AND trade_date >= ? AND trade_date <= ?", symbols, from, to).
		Order("trade_date ASC, symbol ASC").Find(&rows).Error
	return rows, err
}

// UpsertQuotes 幂等写入行情（同一标的同一交易日只保留一条）。
func (r *Repository) UpsertQuotes(ctx context.Context, rows []domain.MarketQuote) error {
	if len(rows) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "symbol"}, {Name: "trade_date"}},
		DoUpdates: clause.AssignmentColumns([]string{"price_scaled", "source", "fetched_at"}),
	}).Create(&rows).Error
}

// LatestQuoteDate 返回指定标的最近一条行情的交易日（无数据返回空串）。
func (r *Repository) LatestQuoteDate(ctx context.Context, symbols []string) (string, error) {
	if len(symbols) == 0 {
		return "", nil
	}
	var latest *string
	err := r.db.WithContext(ctx).Model(&domain.MarketQuote{}).
		Where("symbol IN ?", symbols).
		Select("MAX(trade_date)").Scan(&latest).Error
	if err != nil || latest == nil {
		return "", err
	}
	return *latest, nil
}

// ── 用户资产库 ────────────────────────────────────────────

// ListAssets 读取用户资产库；默认排除已归档条目。
func (r *Repository) ListAssets(ctx context.Context, owner string, includeArchived bool) ([]domain.LedgerPortfolioAsset, error) {
	var rows []domain.LedgerPortfolioAsset
	q := r.db.WithContext(ctx).Where("owner_ref = ?", owner)
	if !includeArchived {
		q = q.Where("archived = ?", false)
	}
	err := q.Order("id ASC").Find(&rows).Error
	return rows, err
}

// GetAsset 按归属查询资产。
func (r *Repository) GetAsset(ctx context.Context, owner string, id uint64) (*domain.LedgerPortfolioAsset, error) {
	var row domain.LedgerPortfolioAsset
	err := r.db.WithContext(ctx).Where("owner_ref = ? AND id = ?", owner, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// GetAssetBySymbol 按代码查询用户资产（用于防重复添加）。
func (r *Repository) GetAssetBySymbol(ctx context.Context, owner, symbol string) (*domain.LedgerPortfolioAsset, error) {
	var row domain.LedgerPortfolioAsset
	err := r.db.WithContext(ctx).Where("owner_ref = ? AND symbol = ?", owner, symbol).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// CreateAsset 新增资产库条目。
func (r *Repository) CreateAsset(ctx context.Context, row *domain.LedgerPortfolioAsset) error {
	return r.db.WithContext(ctx).Create(row).Error
}

// UpdateAsset 更新类别/别名/归档状态（密文与行 MAC 一并刷新）。
func (r *Repository) UpdateAsset(ctx context.Context, row *domain.LedgerPortfolioAsset) error {
	return r.db.WithContext(ctx).Model(&domain.LedgerPortfolioAsset{}).
		Where("id = ? AND owner_ref = ?", row.ID, row.OwnerRef).
		Updates(map[string]any{
			"row_uid":      row.RowUID,
			"alias_cipher": row.AliasCipher,
			"kind":         row.Kind,
			"archived":     row.Archived,
			"key_version":  row.KeyVersion,
			"row_mac":      row.RowMAC,
			"updated_at":   row.UpdatedAt,
		}).Error
}

// CountAssets 统计资产条数（软上限）。
func (r *Repository) CountAssets(ctx context.Context, owner string) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&domain.LedgerPortfolioAsset{}).Where("owner_ref = ?", owner).Count(&n).Error
	return n, err
}

// ListPortfolioSymbols 返回全站被跟踪的标的代码（定时抓取行情用，不含用户信息）。
//
// 现金类资产没有行情，直接排除，避免定时任务做无效抓取。
func (r *Repository) ListPortfolioSymbols(ctx context.Context) ([]string, error) {
	var symbols []string
	err := r.db.WithContext(ctx).Model(&domain.LedgerPortfolioAsset{}).
		Where("archived = ? AND kind <> ?", false, domain.LedgerAssetCash).Distinct().
		Order("symbol ASC").Pluck("symbol", &symbols).Error
	return symbols, err
}

// ── 交易流水 ──────────────────────────────────────────────

// ListTrades 按业务日升序读取用户的全部交易（软删除自动过滤）。
func (r *Repository) ListTrades(ctx context.Context, owner string) ([]domain.LedgerTrade, error) {
	var rows []domain.LedgerTrade
	err := r.db.WithContext(ctx).Where("owner_ref = ?", owner).
		Order("trade_date ASC, id ASC").Find(&rows).Error
	return rows, err
}

// ListTradesByAsset 读取某资产的全部交易（用于类别变更时的兼容性校验）。
func (r *Repository) ListTradesByAsset(ctx context.Context, owner string, assetID uint64) ([]domain.LedgerTrade, error) {
	var rows []domain.LedgerTrade
	err := r.db.WithContext(ctx).Where("owner_ref = ? AND asset_id = ?", owner, assetID).
		Order("trade_date ASC, id ASC").Find(&rows).Error
	return rows, err
}

// GetTrade 按归属查询单笔交易。
func (r *Repository) GetTrade(ctx context.Context, owner string, id uint64) (*domain.LedgerTrade, error) {
	var row domain.LedgerTrade
	err := r.db.WithContext(ctx).Where("owner_ref = ? AND id = ?", owner, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// CreateTrade 新增交易流水。
func (r *Repository) CreateTrade(ctx context.Context, row *domain.LedgerTrade) error {
	return r.db.WithContext(ctx).Create(row).Error
}

// UpdateTrade 回填场外基金净值确认结果。
func (r *Repository) UpdateTrade(ctx context.Context, row *domain.LedgerTrade) error {
	return r.db.WithContext(ctx).Model(&domain.LedgerTrade{}).
		Where("id = ? AND owner_ref = ?", row.ID, row.OwnerRef).
		Updates(map[string]any{
			"row_uid":       row.RowUID,
			"status":        row.Status,
			"risk_type":     row.RiskType,
			"shares_cipher": row.SharesCipher,
			"price_cipher":  row.PriceCipher,
			"fee_cipher":    row.FeeCipher,
			"amount_cipher": row.AmountCipher,
			"note_cipher":   row.NoteCipher,
			"member_cipher": row.MemberCipher,
			"key_version":   row.KeyVersion,
			"row_mac":       row.RowMAC,
			"updated_at":    row.UpdatedAt,
		}).Error
}

// DeleteTrade 软删除交易（保留审计可追溯）。
func (r *Repository) DeleteTrade(ctx context.Context, owner string, id uint64) error {
	return r.db.WithContext(ctx).Where("owner_ref = ? AND id = ?", owner, id).
		Delete(&domain.LedgerTrade{}).Error
}

// CountTrades 统计交易条数（软上限）。
func (r *Repository) CountTrades(ctx context.Context, owner string) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&domain.LedgerTrade{}).Where("owner_ref = ?", owner).Count(&n).Error
	return n, err
}

// ── 现金账户与现金调整 ────────────────────────────────────

// GetCashAccount 读取期初现金（不存在返回 nil, nil）。
func (r *Repository) GetCashAccount(ctx context.Context, owner, currency string) (*domain.LedgerCashAccount, error) {
	var row domain.LedgerCashAccount
	err := r.db.WithContext(ctx).Where("owner_ref = ? AND currency = ?", owner, currency).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ListCashAccounts 读取该用户全部币种的期初现金（导出用）。
func (r *Repository) ListCashAccounts(ctx context.Context, owner string) ([]domain.LedgerCashAccount, error) {
	var rows []domain.LedgerCashAccount
	err := r.db.WithContext(ctx).Where("owner_ref = ?", owner).
		Order("currency ASC").Find(&rows).Error
	return rows, err
}

// UpsertCashAccount 按 (owner, currency) 覆盖写入期初现金。
func (r *Repository) UpsertCashAccount(ctx context.Context, row *domain.LedgerCashAccount) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "owner_ref"}, {Name: "currency"}},
		DoUpdates: clause.Assignments(map[string]any{
			"row_uid":        row.RowUID,
			"opening_date":   row.OpeningDate,
			"opening_cipher": row.OpeningCipher,
			"key_version":    row.KeyVersion,
			"row_mac":        row.RowMAC,
			"updated_at":     row.UpdatedAt,
		}),
	}).Create(row).Error
}

// ListCashAdjustments 按业务日升序读取现金调整。
func (r *Repository) ListCashAdjustments(ctx context.Context, owner string) ([]domain.LedgerCashAdjustment, error) {
	var rows []domain.LedgerCashAdjustment
	err := r.db.WithContext(ctx).Where("owner_ref = ?", owner).
		Order("adjust_date ASC, id ASC").Find(&rows).Error
	return rows, err
}

// CreateCashAdjustment 新增现金调整。
func (r *Repository) CreateCashAdjustment(ctx context.Context, row *domain.LedgerCashAdjustment) error {
	return r.db.WithContext(ctx).Create(row).Error
}

// DeleteCashAdjustment 软删除现金调整。
func (r *Repository) DeleteCashAdjustment(ctx context.Context, owner string, id uint64) error {
	return r.db.WithContext(ctx).Where("owner_ref = ? AND id = ?", owner, id).
		Delete(&domain.LedgerCashAdjustment{}).Error
}

// ListShareAdjustments 按业务日升序读取份额调整。
func (r *Repository) ListShareAdjustments(ctx context.Context, owner string) ([]domain.LedgerShareAdjustment, error) {
	var rows []domain.LedgerShareAdjustment
	err := r.db.WithContext(ctx).Where("owner_ref = ?", owner).
		Order("adjust_date ASC, id ASC").Find(&rows).Error
	return rows, err
}

// CreateShareAdjustment 新增份额调整。
func (r *Repository) CreateShareAdjustment(ctx context.Context, row *domain.LedgerShareAdjustment) error {
	return r.db.WithContext(ctx).Create(row).Error
}

// DeleteShareAdjustment 软删除份额调整。
func (r *Repository) DeleteShareAdjustment(ctx context.Context, owner string, id uint64) error {
	return r.db.WithContext(ctx).Where("owner_ref = ? AND id = ?", owner, id).
		Delete(&domain.LedgerShareAdjustment{}).Error
}

// DeleteQuotesBefore 清理过期行情（保留缓存体积可控；公开数据，可随时重抓）。
func (r *Repository) DeleteQuotesBefore(ctx context.Context, date string) error {
	return r.db.WithContext(ctx).Where("trade_date < ?", date).Delete(&domain.MarketQuote{}).Error
}

// QuoteCoverage 统计指定标的在区间内实际有行情的日期（用于覆盖率提示）。
func (r *Repository) QuoteCoverage(ctx context.Context, symbols []string, from, to string) (int64, error) {
	if len(symbols) == 0 {
		return 0, nil
	}
	var n int64
	err := r.db.WithContext(ctx).Model(&domain.MarketQuote{}).
		Where("symbol IN ? AND trade_date >= ? AND trade_date <= ?", symbols, from, to).
		Count(&n).Error
	return n, err
}
