package service

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"peak/apps/asset-service/internal/repository"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
	"peak/libs/security"
)

// SummaryChild 子类聚合行。
type SummaryChild struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	AmountCents int64  `json:"amount_cents"`
	Count       int    `json:"count"`
	IsFixed     bool   `json:"is_fixed"`
}

// SummaryGroup 分类聚合行。
type SummaryGroup struct {
	Category    string         `json:"category"`
	Label       string         `json:"label"`
	Kind        string         `json:"kind"` // asset / liability
	Color       string         `json:"color"`
	AmountCents int64          `json:"amount_cents"`
	Count       int            `json:"count"`
	Children    []SummaryChild `json:"children"`
}

// SummaryMoneyBucket 四笔钱分桶：活钱/稳健/长期按风险标签，保险按子类。
// 仅统计资产（负债不计入四笔钱）；同一资产只落一个桶，保险优先于风险标签。
type SummaryMoneyBucket struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	AmountCents int64  `json:"amount_cents"`
	Count       int    `json:"count"`
}

// Summary 总览聚合结果（解密后在内存完成，SQL 不接触密文）。
type Summary struct {
	Groups                      []SummaryGroup       `json:"groups"`
	MoneyBuckets                []SummaryMoneyBucket `json:"money_buckets"`
	TotalAssetCents             int64                `json:"total_asset_cents"`
	TotalLiabilityCents         int64                `json:"total_liability_cents"`
	NetAssetCents               int64                `json:"net_asset_cents"`
	ItemCount                   int                  `json:"item_count"`
	InsurancePolicyCount        int                  `json:"insurance_policy_count"`
	InsuranceAnnualPremiumCents int64                `json:"insurance_annual_premium_cents"`
	UpdatedAt                   time.Time            `json:"updated_at"`
	HasForeign                  bool                 `json:"has_foreign"`
	// FxRateDate 本次折算使用的最新汇率日期（含外币时为各币种最新报价日的较早者）。
	FxRateDate      string `json:"fx_rate_date,omitempty"`
	ConsentRequired bool   `json:"consent_required"`
}

// SnapshotBreakdown 快照明细行。
type SnapshotBreakdown struct {
	Category    string `json:"category"`
	Label       string `json:"label"`
	AmountCents int64  `json:"amount_cents"`
	Count       int    `json:"count"`
}

// SnapshotPayload 快照明文载荷（整体加密后落库）。
type SnapshotPayload struct {
	TotalAssetCents     int64               `json:"total_asset_cents"`
	TotalLiabilityCents int64               `json:"total_liability_cents"`
	NetAssetCents       int64               `json:"net_asset_cents"`
	Breakdown           []SnapshotBreakdown `json:"breakdown"`
}

// SnapshotView 快照视图。
type SnapshotView struct {
	Period    string          `json:"period"`
	Payload   SnapshotPayload `json:"payload"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// Summary 返回分类/子类聚合。
//
// memberID 非空时只聚合该成员名下的条目，用于资产组成页按成员查看；
// 过滤在解密后的视图上完成，避免对密文列做 SQL 条件。
func (s *Service) Summary(ctx context.Context, owner string, memberID *uint64) (*Summary, error) {
	return s.SummaryScoped(ctx, owner, memberID, false)
}

// SummaryScoped 按成员范围聚合：memberID 非空看该成员，
// onlySelf 为 true 时只看未归属任何成员的条目（总览里的「我」）。
func (s *Service) SummaryScoped(ctx context.Context, owner string, memberID *uint64, onlySelf bool) (*Summary, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	views, err := s.loadItems(ctx, s.repo, owner)
	if err != nil {
		return nil, err
	}
	if memberID != nil {
		filtered := make([]ItemView, 0, len(views))
		for _, view := range views {
			if view.MemberID != nil && *view.MemberID == *memberID {
				filtered = append(filtered, view)
			}
		}
		views = filtered
	} else if onlySelf {
		filtered := make([]ItemView, 0, len(views))
		for _, view := range views {
			if view.MemberID == nil {
				filtered = append(filtered, view)
			}
		}
		views = filtered
	}
	var autoFilter *uint64
	if memberID != nil {
		autoFilter = memberID
	} else if onlySelf {
		zero := uint64(0)
		autoFilter = &zero
	}
	autoItems, err := s.autoInvestmentItems(ctx, s.repo, owner, autoFilter)
	if err != nil {
		return nil, err
	}
	views = append(views, autoItems...)
	conv, err := s.loadFxConverter(ctx, s.repo, fxItemQuotes(views))
	if err != nil {
		return nil, err
	}
	summary, err := buildSummary(views, conv)
	if err != nil {
		return nil, err
	}
	policies, err := s.loadInsurancePolicies(ctx, s.repo, owner)
	if err != nil {
		return nil, err
	}
	if memberID != nil {
		filtered := make([]InsurancePolicyView, 0, len(policies))
		for _, p := range policies {
			if p.MemberID != nil && *p.MemberID == *memberID {
				filtered = append(filtered, p)
			}
		}
		policies = filtered
	} else if onlySelf {
		filtered := make([]InsurancePolicyView, 0, len(policies))
		for _, p := range policies {
			if p.MemberID == nil {
				filtered = append(filtered, p)
			}
		}
		policies = filtered
	}
	applyInsuranceSummary(summary, policies)
	return summary, nil
}

// applyInsuranceSummary 把保单每年保费与件数并入保险桶（资产标记不再直接产生保险桶）。
func applyInsuranceSummary(summary *Summary, policies []InsurancePolicyView) {
	summary.InsurancePolicyCount = len(policies)
	var annual int64
	for _, p := range policies {
		annual += p.AnnualPremiumCents
	}
	summary.InsuranceAnnualPremiumCents = annual
	for i := range summary.MoneyBuckets {
		if summary.MoneyBuckets[i].Key == "insurance" {
			summary.MoneyBuckets[i].AmountCents = annual
			summary.MoneyBuckets[i].Count = len(policies)
		}
	}
}

// buildSummary 按分类 → 子类聚合，保持元数据中的固定顺序。
// 外币条目按汇率折算为人民币后再累加，保证明细之和与分类/总计一致。
func buildSummary(items []ItemView, conv *fxConverter) (*Summary, error) {
	byCategory := map[string]*SummaryGroup{}
	childIndex := map[string]map[string]int{}
	buckets := []SummaryMoneyBucket{
		{Key: domain.LedgerRiskCash, Label: "活钱"},
		{Key: domain.LedgerRiskStable, Label: "稳健"},
		{Key: domain.LedgerRiskLong, Label: "长期"},
		{Key: "insurance", Label: "保险"},
	}
	bucketIndex := make(map[string]int, len(buckets))
	for i, b := range buckets {
		bucketIndex[b.Key] = i
	}
	var (
		totalAsset, totalLiability int64
		updatedAt                  time.Time
		hasForeign                 bool
	)
	for _, c := range domain.LedgerCategories() {
		byCategory[c.Key] = &SummaryGroup{
			Category: c.Key, Label: c.Label, Kind: c.Kind, Color: c.Color, Children: []SummaryChild{},
		}
		childIndex[c.Key] = map[string]int{}
	}
	for _, item := range items {
		group, ok := byCategory[item.Category]
		if !ok {
			continue
		}
		amount, err := conv.convertCents(item.AmountCents, item.Currency)
		if err != nil {
			return nil, err
		}
		group.AmountCents += amount
		group.Count++
		if domain.LedgerIsLiability(item.Category) {
			totalLiability += amount
		} else {
			totalAsset += amount
			if key := moneyBucketKey(item); key != "" {
				idx := bucketIndex[key]
				buckets[idx].AmountCents += amount
				buckets[idx].Count++
			}
		}
		if item.UpdatedAt.After(updatedAt) {
			updatedAt = item.UpdatedAt
		}
		if normalizeCurrency(item.Currency) != domain.LedgerCurrencyCNY {
			hasForeign = true
		}
		idx, seen := childIndex[item.Category][item.SubType]
		if !seen {
			child := SummaryChild{
				Key: item.SubType, Label: domain.LedgerSubTypeLabel(item.SubType),
				IsFixed: item.Category == domain.LedgerCategoryFixed,
			}
			group.Children = append(group.Children, child)
			idx = len(group.Children) - 1
			childIndex[item.Category][item.SubType] = idx
		}
		group.Children[idx].AmountCents += amount
		group.Children[idx].Count++
	}
	groups := make([]SummaryGroup, 0, len(byCategory))
	for _, c := range domain.LedgerCategories() {
		group := byCategory[c.Key]
		sort.SliceStable(group.Children, func(i, j int) bool {
			return group.Children[i].AmountCents > group.Children[j].AmountCents
		})
		groups = append(groups, *group)
	}
	summary := &Summary{
		Groups: groups, MoneyBuckets: buckets, TotalAssetCents: totalAsset, TotalLiabilityCents: totalLiability,
		NetAssetCents: totalAsset - totalLiability, ItemCount: len(items),
		UpdatedAt: updatedAt, HasForeign: hasForeign,
	}
	if hasForeign && conv != nil {
		summary.FxRateDate = conv.rateDate
	}
	return summary, nil
}

// moneyBucketKey 返回资产所属四笔钱分桶；未标记、固定类型或负债不归入活钱/稳健/长期，
// 固定类型仅在资产趋势快照明细中单独成桶；保险桶由保单每年保费单独汇总（见 applyInsuranceSummary）。
func moneyBucketKey(item ItemView) string {
	if domain.LedgerIsLiability(item.Category) {
		return ""
	}
	switch item.RiskType {
	case domain.LedgerRiskCash, domain.LedgerRiskStable, domain.LedgerRiskLong:
		return item.RiskType
	default:
		return ""
	}
}

// recomputeSnapshot 重算并覆盖当月快照（与条目写入同事务）。
func (s *Service) recomputeSnapshot(ctx context.Context, repo *repository.Repository, owner string, dek []byte, keyVersion int) error {
	views, err := s.loadItems(ctx, repo, owner)
	if err != nil {
		return err
	}
	auto, err := s.autoInvestmentItems(ctx, repo, owner, nil)
	if err != nil {
		return err
	}
	views = append(views, auto...)
	conv, err := s.loadFxConverter(ctx, repo, fxItemQuotes(views))
	if err != nil {
		return err
	}
	summary, err := buildSummary(views, conv)
	if err != nil {
		return err
	}
	totalAsset, totalLiability, netAsset := snapshotTotals(summary)
	payload := SnapshotPayload{
		TotalAssetCents: totalAsset, TotalLiabilityCents: totalLiability,
		NetAssetCents: netAsset, Breakdown: snapshotBreakdown(summary, views),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	period := domain.LedgerPeriod(now)
	sealed, err := s.keys.Seal(dek, raw, security.BuildAAD(owner, period, "snapshot"))
	if err != nil {
		return err
	}
	return repo.UpsertSnapshot(ctx, &domain.LedgerSnapshot{
		OwnerRef: owner, Period: period, PayloadCipher: sealed,
		KeyVersion: keyVersion, UpdatedAt: now,
	})
}

// refreshPortfolioSnapshot 在收益页写操作后重算当月快照，
// 使资产组成/资产趋势中的投资理财与自动核算结果保持一致。
func (s *Service) refreshPortfolioSnapshot(ctx context.Context, repo *repository.Repository, owner string) error {
	dek, keyVersion, err := s.dekFor(ctx, repo, owner)
	if err != nil {
		return err
	}
	return s.recomputeSnapshot(ctx, repo, owner, dek, keyVersion)
}

// snapshotTotals 把汇总金额收敛到快照可存储的非负口径，保证导出后可再次导入。
func snapshotTotals(summary *Summary) (totalAsset, totalLiability, netAsset int64) {
	totalAsset = summary.TotalAssetCents
	if totalAsset < 0 {
		totalAsset = 0
	}
	totalLiability = summary.TotalLiabilityCents
	if totalLiability < 0 {
		totalLiability = 0
	}
	if totalLiability > totalAsset {
		totalLiability = totalAsset
	}
	return totalAsset, totalLiability, totalAsset - totalLiability
}

// snapshotBreakdown 按标记的资产类型分桶生成快照明细；未标记资产归入「其他」，
// 负债单列，便于总览趋势展示。账户现金可能为负（未录入期初资金等），快照明细
// 要求非负，因此先将负桶归零，再从其余正桶中依次扣减，保持分项合计与总资产一致。
func snapshotBreakdown(summary *Summary, views []ItemView) []SnapshotBreakdown {
	buckets := map[string]SummaryMoneyBucket{}
	for _, b := range summary.MoneyBuckets {
		buckets[b.Key] = b
	}
	cash, stable, long := buckets[domain.LedgerRiskCash], buckets[domain.LedgerRiskStable], buckets[domain.LedgerRiskLong]
	var fixedAmount int64
	fixedCount := 0
	for _, item := range views {
		if !domain.LedgerIsLiability(item.Category) && item.RiskType == domain.LedgerRiskFixed {
			fixedAmount += item.AmountCents
			fixedCount++
		}
	}
	markedAmount := cash.AmountCents + stable.AmountCents + long.AmountCents + fixedAmount
	markedCount := cash.Count + stable.Count + long.Count + fixedCount
	liabilityCount := 0
	for _, g := range summary.Groups {
		if g.Category == domain.LedgerCategoryLiability {
			liabilityCount += g.Count
		}
	}
	totalAsset, totalLiability, _ := snapshotTotals(summary)
	assetCount := summary.ItemCount - liabilityCount
	otherAmount := totalAsset - markedAmount
	otherCount := assetCount - markedCount
	rows := []struct {
		key    string
		amount int64
		count  int
	}{
		{domain.LedgerRiskCash, cash.AmountCents, cash.Count},
		{domain.LedgerRiskStable, stable.AmountCents, stable.Count},
		{domain.LedgerRiskLong, long.AmountCents, long.Count},
		{domain.LedgerRiskFixed, fixedAmount, fixedCount},
		{domain.LedgerSnapshotOther, otherAmount, otherCount},
	}
	var assetSum int64
	for i := range rows {
		if rows[i].count < 0 {
			rows[i].count = 0
		}
		if rows[i].amount < 0 {
			rows[i].amount = 0
		}
		assetSum += rows[i].amount
	}
	for excess := assetSum - totalAsset; excess > 0; {
		maxIdx := -1
		for i := range rows {
			if rows[i].amount > 0 && (maxIdx < 0 || rows[i].amount > rows[maxIdx].amount) {
				maxIdx = i
			}
		}
		if maxIdx < 0 {
			break
		}
		take := rows[maxIdx].amount
		if take > excess {
			take = excess
		}
		rows[maxIdx].amount -= take
		excess -= take
	}
	rows = append(rows, struct {
		key    string
		amount int64
		count  int
	}{domain.LedgerCategoryLiability, totalLiability, liabilityCount})
	out := make([]SnapshotBreakdown, 0, len(rows))
	for _, row := range rows {
		if row.count == 0 && row.amount == 0 {
			continue
		}
		if row.count < 0 {
			row.count = 0
		}
		out = append(out, SnapshotBreakdown{
			Category: row.key, Label: domain.LedgerSnapshotCategoryLabel(row.key),
			AmountCents: row.amount, Count: row.count,
		})
	}
	return out
}

// Snapshots 返回指定年份的月度快照（解密后）。
// year == "all" 返回记账以来全部月份的月度快照，供总览资产趋势使用。
func (s *Service) Snapshots(ctx context.Context, owner, year string) ([]SnapshotView, error) {
	all := year == "all"
	if !all {
		if year == "" {
			year = s.now().UTC().Format("2006")
		}
		if len(year) != 4 {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "年份格式应为 YYYY")
		}
	}
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	var (
		rows []domain.LedgerSnapshot
		err  error
	)
	if all {
		rows, err = s.repo.ListAllSnapshots(ctx, owner)
	} else {
		rows, err = s.repo.ListSnapshots(ctx, owner, year+"-")
	}
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []SnapshotView{}, nil
	}
	dek, _, err := s.dekFor(ctx, s.repo, owner)
	if err != nil {
		return nil, err
	}
	out := make([]SnapshotView, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		plain, err := s.keys.Open(dek, row.PayloadCipher, security.BuildAAD(owner, row.Period, "snapshot"))
		if err != nil {
			return nil, bizerr.New(bizerr.CodeInternal, "快照解密失败")
		}
		var payload SnapshotPayload
		if err := json.Unmarshal(plain, &payload); err != nil {
			return nil, bizerr.New(bizerr.CodeInternal, "快照数据格式损坏")
		}
		out = append(out, SnapshotView{Period: row.Period, Payload: payload, UpdatedAt: row.UpdatedAt})
	}
	return out, nil
}

// sortItems 更新时间倒序，ID 倒序兜底。
func sortItems(items []ItemView) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].UpdatedAt.Equal(items[j].UpdatedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
}
