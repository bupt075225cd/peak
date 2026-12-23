package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"peak/libs/domain"
)

// ── 年度现金流：预算项 ────────────────────────────────────

// ListCashflowItems 读取该用户全部未删除的预算项（按方向与排序号）。
func (r *Repository) ListCashflowItems(ctx context.Context, owner string) ([]domain.LedgerCashflowItem, error) {
	var rows []domain.LedgerCashflowItem
	err := r.db.WithContext(ctx).Where("owner_ref = ?", owner).
		Order("sort_order ASC, id ASC").Find(&rows).Error
	return rows, err
}

// ListCashflowItemsByYear 读取该用户某年度的预算项（按方向与排序号）。
func (r *Repository) ListCashflowItemsByYear(ctx context.Context, owner, year string) ([]domain.LedgerCashflowItem, error) {
	var rows []domain.LedgerCashflowItem
	err := r.db.WithContext(ctx).Where("owner_ref = ? AND year = ?", owner, year).
		Order("sort_order ASC, id ASC").Find(&rows).Error
	return rows, err
}

// ListCashflowItemsWithoutYear 读取年维度上线前的历史预算项（跨用户，供启动迁移回填）。
func (r *Repository) ListCashflowItemsWithoutYear(ctx context.Context) ([]domain.LedgerCashflowItem, error) {
	var rows []domain.LedgerCashflowItem
	err := r.db.WithContext(ctx).Where("year IS NULL OR year = ''").
		Order("owner_ref ASC, id ASC").Find(&rows).Error
	return rows, err
}

// UpdateCashflowItemYear 为历史预算项回填所属年度并写入重算后的行 MAC。
//
// updated_at 参与行 MAC，必须与 year/row_mac 在同一条 UPDATE 中显式写入：
// GORM 的 Updates 会自动刷新 updated_at，若不同步写回重算 MAC 所用的时间，
// 落库的 MAC 立刻失效，读取时报"数据完整性校验失败"。
// 返回是否命中待回填的行（已被并发回填或删除时为 false）。
func (r *Repository) UpdateCashflowItemYear(ctx context.Context, row *domain.LedgerCashflowItem) (bool, error) {
	res := r.db.WithContext(ctx).Model(&domain.LedgerCashflowItem{}).
		Where("id = ? AND owner_ref = ? AND (year IS NULL OR year = '')", row.ID, row.OwnerRef).
		Updates(map[string]any{
			"year":       row.Year,
			"row_mac":    row.RowMAC,
			"updated_at": row.UpdatedAt,
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// GetCashflowItem 按归属查询单个预算项。
func (r *Repository) GetCashflowItem(ctx context.Context, owner string, id uint64) (*domain.LedgerCashflowItem, error) {
	var row domain.LedgerCashflowItem
	err := r.db.WithContext(ctx).Where("owner_ref = ? AND id = ?", owner, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// CountCashflowItems 统计预算项条数。
func (r *Repository) CountCashflowItems(ctx context.Context, owner string) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&domain.LedgerCashflowItem{}).Where("owner_ref = ?", owner).Count(&n).Error
	return n, err
}

// CountCashflowItemsByYear 统计某年度的预算项条数（年度上限按年计算）。
func (r *Repository) CountCashflowItemsByYear(ctx context.Context, owner, year string) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&domain.LedgerCashflowItem{}).
		Where("owner_ref = ? AND year = ?", owner, year).Count(&n).Error
	return n, err
}

// CreateCashflowItem 新增预算项。
func (r *Repository) CreateCashflowItem(ctx context.Context, row *domain.LedgerCashflowItem) error {
	return r.db.WithContext(ctx).Create(row).Error
}

// UpdateCashflowItem 以 version 为条件更新预算项；未命中视为并发冲突。
//
// updated_at 参与行 MAC，显式写入算法使用的同一时间，避免 GORM 自动刷新时间
// 导致写入的 MAC 与库内时间不一致。
func (r *Repository) UpdateCashflowItem(ctx context.Context, row *domain.LedgerCashflowItem, expectVersion uint32) (bool, error) {
	res := r.db.WithContext(ctx).Model(&domain.LedgerCashflowItem{}).
		Where("id = ? AND owner_ref = ? AND version = ?", row.ID, row.OwnerRef, expectVersion).
		Updates(map[string]any{
			"direction":     row.Direction,
			"kind":          row.Kind,
			"frequency":     row.Frequency,
			"expense_type":  row.ExpenseType,
			"is_passive":    row.IsPassive,
			"sort_order":    row.SortOrder,
			"name_cipher":   row.NameCipher,
			"amount_cipher": row.AmountCipher,
			"key_version":   row.KeyVersion,
			"version":       row.Version,
			"row_mac":       row.RowMAC,
			"updated_at":    row.UpdatedAt,
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// DeleteCashflowItem 软删除预算项（已记录的实际金额保留）。
func (r *Repository) DeleteCashflowItem(ctx context.Context, owner string, id uint64) error {
	return r.db.WithContext(ctx).Where("owner_ref = ? AND id = ?", owner, id).
		Delete(&domain.LedgerCashflowItem{}).Error
}

// ReorderCashflowItems 批量写入排序号与对应的行 MAC（sort_order 参与 MAC）。
func (r *Repository) ReorderCashflowItems(ctx context.Context, owner string, rows []domain.LedgerCashflowItem) error {
	for i := range rows {
		row := &rows[i]
		if err := r.db.WithContext(ctx).Model(&domain.LedgerCashflowItem{}).
			Where("owner_ref = ? AND id = ?", owner, row.ID).
			Updates(map[string]any{"sort_order": row.SortOrder, "row_mac": row.RowMAC, "updated_at": row.UpdatedAt}).Error; err != nil {
			return err
		}
	}
	return nil
}

// ── 年度现金流：项目级月度收支记录 ──────────────────────────

// ListCashflowEntries 读取某年度的项目级月度记录（month 形如 2026-01）。
func (r *Repository) ListCashflowEntries(ctx context.Context, owner, year string) ([]domain.LedgerCashflowEntry, error) {
	var rows []domain.LedgerCashflowEntry
	err := r.db.WithContext(ctx).Where("owner_ref = ? AND month LIKE ?", owner, year+"-%").
		Order("month ASC, item_id ASC, id ASC").Find(&rows).Error
	return rows, err
}

// ListAllCashflowEntries 读取该用户全部项目级月度记录（导出用）。
func (r *Repository) ListAllCashflowEntries(ctx context.Context, owner string) ([]domain.LedgerCashflowEntry, error) {
	var rows []domain.LedgerCashflowEntry
	err := r.db.WithContext(ctx).Where("owner_ref = ?", owner).
		Order("month ASC, item_id ASC, id ASC").Find(&rows).Error
	return rows, err
}

// GetCashflowEntry 按归属查询单条月度记录。
func (r *Repository) GetCashflowEntry(ctx context.Context, owner string, id uint64) (*domain.LedgerCashflowEntry, error) {
	var row domain.LedgerCashflowEntry
	err := r.db.WithContext(ctx).Where("owner_ref = ? AND id = ?", owner, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// GetCashflowEntryByItemMonth 查询项目在某月的记录（收入每月至多一条）。
func (r *Repository) GetCashflowEntryByItemMonth(ctx context.Context, owner string, itemID uint64, month string) (*domain.LedgerCashflowEntry, error) {
	var row domain.LedgerCashflowEntry
	err := r.db.WithContext(ctx).
		Where("owner_ref = ? AND item_id = ? AND month = ?", owner, itemID, month).
		Order("id ASC").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// CreateCashflowEntry 新增项目级月度记录。
func (r *Repository) CreateCashflowEntry(ctx context.Context, row *domain.LedgerCashflowEntry) error {
	return r.db.WithContext(ctx).Create(row).Error
}

// UpdateCashflowEntry 以 version 为条件更新月度记录。
//
// updated_at 参与行 MAC，显式写入算法使用的同一时间。
func (r *Repository) UpdateCashflowEntry(ctx context.Context, row *domain.LedgerCashflowEntry, expectVersion uint32) (bool, error) {
	res := r.db.WithContext(ctx).Model(&domain.LedgerCashflowEntry{}).
		Where("id = ? AND owner_ref = ? AND version = ?", row.ID, row.OwnerRef, expectVersion).
		Updates(map[string]any{
			"month":         row.Month,
			"amount_cipher": row.AmountCipher,
			"note_cipher":   row.NoteCipher,
			"key_version":   row.KeyVersion,
			"version":       row.Version,
			"row_mac":       row.RowMAC,
			"updated_at":    row.UpdatedAt,
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// DeleteCashflowEntry 物理删除单条月度记录。
func (r *Repository) DeleteCashflowEntry(ctx context.Context, owner string, id uint64) error {
	return r.db.WithContext(ctx).Where("owner_ref = ? AND id = ?", owner, id).
		Delete(&domain.LedgerCashflowEntry{}).Error
}

// DeleteCashflowEntriesByItem 物理删除某预算项的全部月度记录（删除项目时级联清理）。
func (r *Repository) DeleteCashflowEntriesByItem(ctx context.Context, owner string, itemID uint64) error {
	return r.db.WithContext(ctx).Where("owner_ref = ? AND item_id = ?", owner, itemID).
		Delete(&domain.LedgerCashflowEntry{}).Error
}

// ── 年度现金流：自动生成标记 ──────────────────────────────

// ListCashflowAutoRecords 读取某年度已自动生成过追踪记录的标记。
func (r *Repository) ListCashflowAutoRecords(ctx context.Context, owner, year string) ([]domain.LedgerCashflowAutoRecord, error) {
	var rows []domain.LedgerCashflowAutoRecord
	err := r.db.WithContext(ctx).Where("owner_ref = ? AND month LIKE ?", owner, year+"-%").
		Order("item_id ASC, month ASC").Find(&rows).Error
	return rows, err
}

// ListAllCashflowAutoRecords 读取该用户全部自动生成标记（导出用）。
func (r *Repository) ListAllCashflowAutoRecords(ctx context.Context, owner string) ([]domain.LedgerCashflowAutoRecord, error) {
	var rows []domain.LedgerCashflowAutoRecord
	err := r.db.WithContext(ctx).Where("owner_ref = ?", owner).
		Order("item_id ASC, month ASC").Find(&rows).Error
	return rows, err
}

// CreateCashflowAutoRecord 写入自动生成标记；唯一索引冲突时忽略（幂等）。
func (r *Repository) CreateCashflowAutoRecord(ctx context.Context, row *domain.LedgerCashflowAutoRecord) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(row).Error
}

// DeleteCashflowAutoRecordsByItem 删除某预算项的全部自动生成标记（删除项目时级联清理）。
func (r *Repository) DeleteCashflowAutoRecordsByItem(ctx context.Context, owner string, itemID uint64) error {
	return r.db.WithContext(ctx).Where("owner_ref = ? AND item_id = ?", owner, itemID).
		Delete(&domain.LedgerCashflowAutoRecord{}).Error
}
