package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"peak/libs/domain"
)

// ── 年度收支 ──────────────────────────────────────────────

// ListIncomeEntries 按年度读取该用户全部收支流水（业务日正序）。
func (r *Repository) ListIncomeEntries(ctx context.Context, owner, year string) ([]domain.LedgerIncomeEntry, error) {
	var rows []domain.LedgerIncomeEntry
	err := r.db.WithContext(ctx).Where("owner_ref = ? AND year = ?", owner, year).
		Order("occur_date ASC, id ASC").Find(&rows).Error
	return rows, err
}

// ListAllIncomeEntries 读取该用户全部年度的收支流水（导出用）。
func (r *Repository) ListAllIncomeEntries(ctx context.Context, owner string) ([]domain.LedgerIncomeEntry, error) {
	var rows []domain.LedgerIncomeEntry
	err := r.db.WithContext(ctx).Where("owner_ref = ?", owner).
		Order("year ASC, occur_date ASC, id ASC").Find(&rows).Error
	return rows, err
}

// GetIncomeEntry 按归属查询单条收支流水。
func (r *Repository) GetIncomeEntry(ctx context.Context, owner string, id uint64) (*domain.LedgerIncomeEntry, error) {
	var row domain.LedgerIncomeEntry
	err := r.db.WithContext(ctx).Where("owner_ref = ? AND id = ?", owner, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// CountIncomeEntries 统计收支流水条数（用于条数上限判断）。
func (r *Repository) CountIncomeEntries(ctx context.Context, owner string) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&domain.LedgerIncomeEntry{}).Where("owner_ref = ?", owner).Count(&n).Error
	return n, err
}

// CreateIncomeEntry 新增收支流水。
func (r *Repository) CreateIncomeEntry(ctx context.Context, row *domain.LedgerIncomeEntry) error {
	return r.db.WithContext(ctx).Create(row).Error
}

// UpdateIncomeEntry 以 version 为条件更新；未命中视为并发冲突。
func (r *Repository) UpdateIncomeEntry(ctx context.Context, row *domain.LedgerIncomeEntry, expectVersion uint32) (bool, error) {
	res := r.db.WithContext(ctx).Model(&domain.LedgerIncomeEntry{}).
		Where("id = ? AND owner_ref = ? AND version = ?", row.ID, row.OwnerRef, expectVersion).
		Updates(map[string]any{
			"year":        row.Year,
			"occur_date":  row.OccurDate,
			"direction":   row.Direction,
			"category":    row.Category,
			"sub_cipher":  row.SubCipher,
			"amt_cipher":  row.AmtCipher,
			"note_cipher": row.NoteCipher,
			"key_version": row.KeyVersion,
			"version":     row.Version,
			"row_mac":     row.RowMAC,
		})
	if res.Error != nil {
		return false, res.Error
	}
	if res.RowsAffected == 1 {
		if err := r.db.WithContext(ctx).Model(&domain.LedgerIncomeEntry{}).
			Where("id = ? AND owner_ref = ?", row.ID, row.OwnerRef).
			UpdateColumn("updated_at", row.UpdatedAt).Error; err != nil {
			return false, err
		}
	}
	return res.RowsAffected == 1, nil
}

// DeleteIncomeEntry 软删除收支流水。
func (r *Repository) DeleteIncomeEntry(ctx context.Context, owner string, id uint64) error {
	return r.db.WithContext(ctx).Where("owner_ref = ? AND id = ?", owner, id).
		Delete(&domain.LedgerIncomeEntry{}).Error
}
