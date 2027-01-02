package service

import (
	"context"

	"peak/apps/asset-service/internal/repository"
	"peak/libs/domain"
)

// 自动投资资产在资产组成中的子类映射与展示常量。
const (
	autoCashItemName       = "账户现金"
	autoCashSubType        = "account_cash"
	autoInvestmentNote     = ""
	autoInvestmentCurrency = domain.LedgerCurrencyCNY
	// autoInvestmentIDBase 自动条目虚拟 ID 起点：远高于数据库自增 ID，
	// 同时保持在浏览器安全整数范围内，便于前端作为行键与只读标识。
	autoInvestmentIDBase uint64 = 1_000_000_000_000_000
)

// autoInvestmentItems 把收益页自动核算结果转换为资产组成的只读投资理财条目。
//
// 金额口径与收益页 asset_cents 完全一致：各持仓市值 + 账户现金；现金以
// 「账户现金」条目展示并归入活钱分桶，持仓按交易类型归入稳健/长期分桶。
func (s *Service) autoInvestmentItems(
	ctx context.Context,
	repo *repository.Repository,
	owner string,
	memberFilter *uint64,
) ([]ItemView, error) {
	view, err := s.returnsRangeForMemberWithRepo(ctx, repo, owner, "", "", memberFilter, false)
	if err != nil {
		return nil, err
	}
	updatedAt := s.nowUTC()
	items := make([]ItemView, 0, len(view.Positions)+1)

	cashMemberID, cashMemberName, err := s.autoCashMember(ctx, repo, owner, memberFilter)
	if err != nil {
		return nil, err
	}
	if view.CashCents != 0 {
		items = append(items, ItemView{
			ID: autoInvestmentIDBase, Name: autoCashItemName, Category: domain.LedgerCategoryInvestment,
			SubType: autoCashSubType, AmountCents: view.CashCents, Currency: autoInvestmentCurrency,
			RiskType: domain.LedgerRiskCash, MemberID: cashMemberID, MemberName: cashMemberName,
			Note: autoInvestmentNote, Version: 0, UpdatedAt: updatedAt, ReadOnly: true,
		})
	}
	nextID := autoInvestmentIDBase + 1
	for _, position := range view.Positions {
		if position.ValueCents == 0 {
			continue
		}
		name := position.Name
		if name == "" {
			name = position.Symbol
		}
		riskType := normalizedTradeRisk(position.RiskType)
		items = append(items, ItemView{
			ID: nextID, Name: name, Category: domain.LedgerCategoryInvestment,
			SubType: autoInvestmentSubType(position.Kind), AmountCents: position.ValueCents,
			Currency: autoInvestmentCurrency, RiskType: riskType,
			MemberID: position.MemberID, MemberName: position.MemberName,
			Note: autoInvestmentNote, Version: 0, UpdatedAt: updatedAt, ReadOnly: true,
		})
		nextID++
	}
	return items, nil
}

// autoCashMember 返回现金条目的成员归属与昵称快照（仅成员筛选口径需要）。
func (s *Service) autoCashMember(
	ctx context.Context,
	repo *repository.Repository,
	owner string,
	memberFilter *uint64,
) (*uint64, string, error) {
	if memberFilter == nil || *memberFilter == 0 {
		return nil, "", nil
	}
	id := *memberFilter
	member, err := repo.GetMember(ctx, owner, id)
	if err != nil {
		return nil, "", err
	}
	if member == nil {
		return &id, "", nil
	}
	dek, _, err := s.dekFor(ctx, repo, owner)
	if err != nil {
		return nil, "", err
	}
	name, err := s.openMember(dek, member)
	if err != nil {
		return nil, "", err
	}
	return &id, name, nil
}

// autoInvestmentSubType 把资产库类别映射到投资理财子类。
func autoInvestmentSubType(kind string) string {
	switch kind {
	case domain.LedgerAssetStock:
		return "stock"
	case domain.LedgerAssetBond:
		return "bond"
	default:
		return "fund"
	}
}
