package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"peak/libs/domain"
)

// ── 外币汇率（公开市场数据，不按用户隔离） ────────────────

// ListFxRates 读取指定币种在 [from, to] 区间的汇率，按币种与日期升序。
func (r *Repository) ListFxRates(ctx context.Context, quotes []string, from, to string) ([]domain.LedgerFxRate, error) {
	if len(quotes) == 0 {
		return nil, nil
	}
	var rows []domain.LedgerFxRate
	err := r.db.WithContext(ctx).
		Where("quote IN ? AND rate_date >= ? AND rate_date <= ?", quotes, from, to).
		Order("quote ASC, rate_date ASC").Find(&rows).Error
	return rows, err
}

// UpsertFxRates 幂等写入汇率（同一币种同一报价日只保留一条）。
func (r *Repository) UpsertFxRates(ctx context.Context, rows []domain.LedgerFxRate) error {
	if len(rows) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "quote"}, {Name: "rate_date"}},
		DoUpdates: clause.AssignmentColumns([]string{"rate_micros", "source", "fetched_at"}),
	}).Create(&rows).Error
}

// LatestFxRates 读取各币种最新一条汇率；无记录的币种不出现在返回列表中。
func (r *Repository) LatestFxRates(ctx context.Context, quotes []string) ([]domain.LedgerFxRate, error) {
	out := make([]domain.LedgerFxRate, 0, len(quotes))
	for _, quote := range quotes {
		var row domain.LedgerFxRate
		err := r.db.WithContext(ctx).Where("quote = ?", quote).Order("rate_date DESC").First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}
