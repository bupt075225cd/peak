package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"peak/apps/asset-service/internal/repository"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
	"peak/libs/security"
)

// MaxCashflowItems 预算项条数上限。
const MaxCashflowItems = 200

// CashflowItemInput 新增/更新预算项的输入。
type CashflowItemInput struct {
	// Year 预算所属年度（YYYY）；创建时留空默认当前年度。
	Year        string `json:"year"`
	Direction   string `json:"direction"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	AmountCents int64  `json:"amount_cents"`
	Frequency   string `json:"frequency"`
	ExpenseType string `json:"expense_type"`
	IsPassive   bool   `json:"is_passive"`
}

// CashflowItemUpdate 更新输入，携带客户端版本号做乐观锁。
type CashflowItemUpdate struct {
	CashflowItemInput
	Version uint32 `json:"version"`
}

// CashflowItemView 解密后的预算项视图。
type CashflowItemView struct {
	ID               uint64    `json:"id"`
	Year             string    `json:"year"`
	Direction        string    `json:"direction"`
	Kind             string    `json:"kind"`
	KindLabel        string    `json:"kind_label"`
	Icon             string    `json:"icon"`
	Name             string    `json:"name"`
	AmountCents      int64     `json:"amount_cents"`
	Frequency        string    `json:"frequency"`
	FrequencyLabel   string    `json:"frequency_label"`
	AnnualCents      int64     `json:"annual_cents"`
	ExpenseType      string    `json:"expense_type"`
	ExpenseTypeLabel string    `json:"expense_type_label"`
	IsPassive        bool      `json:"is_passive"`
	SortOrder        int       `json:"sort_order"`
	Version          uint32    `json:"version"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// CashflowPlanned 年度预估与派生指标。
type CashflowPlanned struct {
	IncomeCents  int64 `json:"income_cents"`
	ExpenseCents int64 `json:"expense_cents"`
	BalanceCents int64 `json:"balance_cents"`
	// BalanceRate 结余率 = 结余 ÷ 收入；收入为 0 时为 null。
	BalanceRate        *float64 `json:"balance_rate"`
	PassiveIncomeCents int64    `json:"passive_income_cents"`
	StableExpenseCents int64    `json:"stable_expense_cents"`
	// FinancialFreedom 财务自由度 = 被动收入 ÷ 固定支出；固定支出为 0 时为 null。
	FinancialFreedom *float64 `json:"financial_freedom"`
}

// CashflowMonthView 某月的计划金额与实际总额（由项目级记录聚合）。
type CashflowMonthView struct {
	Month               string `json:"month"`
	PlannedIncomeCents  int64  `json:"planned_income_cents"`
	PlannedExpenseCents int64  `json:"planned_expense_cents"`
	ActualIncomeCents   int64  `json:"actual_income_cents"`
	ActualExpenseCents  int64  `json:"actual_expense_cents"`
	Recorded            bool   `json:"recorded"`
}

// CashflowEntryView 项目级月度收支记录。
type CashflowEntryView struct {
	ID          uint64    `json:"id"`
	ItemID      uint64    `json:"item_id"`
	Direction   string    `json:"direction"`
	Month       string    `json:"month"`
	AmountCents int64     `json:"amount_cents"`
	Note        string    `json:"note"`
	Version     uint32    `json:"version"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CashflowSummary 年度现金流汇总。
type CashflowSummary struct {
	Year    string              `json:"year"`
	Items   []CashflowItemView  `json:"items"`
	Planned CashflowPlanned     `json:"planned"`
	Months  []CashflowMonthView `json:"months"`
	// Entries 该年度全部项目级月度记录，前端按项目/月份分组渲染追踪区。
	Entries []CashflowEntryView `json:"entries"`
}

// CashflowIncomeMonthItem 修正某月某个收入项目的金额；0 表示按该月 0 元记录。
type CashflowIncomeMonthItem struct {
	ItemID      uint64 `json:"item_id"`
	AmountCents int64  `json:"amount_cents"`
}

// CashflowIncomeMonthInput 批量修正某月收入（收入追踪弹层一次保存整月）。
type CashflowIncomeMonthInput struct {
	Items []CashflowIncomeMonthItem `json:"items"`
}

// CashflowExpenseMonthItem 修正某月某个支出项目的金额；0 表示按该月 0 元记录。
type CashflowExpenseMonthItem struct {
	ItemID      uint64 `json:"item_id"`
	AmountCents int64  `json:"amount_cents"`
}

// CashflowExpenseMonthInput 批量修正某月支出（支出追踪弹层一次保存整月）。
type CashflowExpenseMonthInput struct {
	Items []CashflowExpenseMonthItem `json:"items"`
}

// CashflowEntryInput 新增/修正一条项目级月度记录。
type CashflowEntryInput struct {
	Month       string `json:"month"`
	AmountCents int64  `json:"amount_cents"`
	Note        string `json:"note"`
	Version     uint32 `json:"version"`
}

// cashflowAutoNote 自动生成追踪记录的备注，便于在明细里区分。
const cashflowAutoNote = "自动生成"

// cashflowAutoMonths 返回需要自动补齐追踪记录的自然月：
// 今年为 1 月至当前月，往年补齐 12 个月，未来年度不生成。
func cashflowAutoMonths(year string, now time.Time) []string {
	currentYear := now.Format("2006")
	if year > currentYear {
		return nil
	}
	end := 12
	if year == currentYear {
		end = int(now.Month())
	}
	months := make([]string, 0, end)
	for month := 1; month <= end; month++ {
		months = append(months, fmt.Sprintf("%s-%02d", year, month))
	}
	return months
}

// cashflowMonthNumber 从 YYYY-MM 取出月份序号（1~12）。
func cashflowMonthNumber(month string) int {
	if len(month) != 7 {
		return 0
	}
	value, err := strconv.Atoi(month[5:7])
	if err != nil {
		return 0
	}
	return value
}

// cashflowMonthlyAllocation 返回预算项某月应生成的金额：
// 月度预算直接取每期金额，年度/季度预算按年额平摊到 12 个月，余数补到 12 月。
func cashflowMonthlyAllocation(item CashflowItemView, monthNumber int) int64 {
	if item.Frequency == domain.CashflowFrequencyMonthly {
		return item.AmountCents
	}
	if item.AnnualCents <= 0 {
		return 0
	}
	amount := item.AnnualCents / 12
	if monthNumber == 12 {
		amount += item.AnnualCents % 12
	}
	return amount
}

func cashflowAutoKey(itemID uint64, month string) string {
	return fmt.Sprintf("%d|%s", itemID, month)
}

// ensureCashflowAutoEntries 在自然月开始时按预算补齐月度追踪记录。
//
// 已存在记录或已标记生成过的项目月份跳过；用户删除自动记录后标记仍在，
// 下次加载不会重新生成。仅在读取年度汇总时按需补齐。
func (s *Service) ensureCashflowAutoEntries(ctx context.Context, owner, year string, items []CashflowItemView) error {
	months := cashflowAutoMonths(year, s.now())
	if len(months) == 0 || len(items) == 0 {
		return nil
	}
	return s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		marks, err := tx.ListCashflowAutoRecords(ctx, owner, year)
		if err != nil {
			return err
		}
		marked := make(map[string]bool, len(marks))
		for i := range marks {
			marked[cashflowAutoKey(marks[i].ItemID, marks[i].Month)] = true
		}
		rows, err := tx.ListCashflowEntries(ctx, owner, year)
		if err != nil {
			return err
		}
		existing := make(map[string]bool, len(rows))
		for i := range rows {
			existing[cashflowAutoKey(rows[i].ItemID, rows[i].Month)] = true
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		now := s.nowUTC()
		for _, item := range items {
			for _, month := range months {
				key := cashflowAutoKey(item.ID, month)
				if marked[key] {
					continue
				}
				amount := cashflowMonthlyAllocation(item, cashflowMonthNumber(month))
				if amount <= 0 {
					continue
				}
				if !existing[key] {
					rowUID, err := security.NewRowUID()
					if err != nil {
						return err
					}
					row := &domain.LedgerCashflowEntry{
						OwnerRef: owner, RowUID: rowUID, ItemID: item.ID, Direction: item.Direction,
						Month: month, KeyVersion: keyVersion, Version: 1, CreatedAt: now, UpdatedAt: now,
					}
					if err := s.fillCashflowEntryCiphers(row, dek, amount, cashflowAutoNote); err != nil {
						return err
					}
					row.RowMAC = s.keys.RowMAC(s.cashflowEntryRow(row).Canonical())
					if err := tx.CreateCashflowEntry(ctx, row); err != nil {
						return err
					}
					existing[key] = true
				}
				if err := tx.CreateCashflowAutoRecord(ctx, &domain.LedgerCashflowAutoRecord{
					OwnerRef: owner, ItemID: item.ID, Month: month, CreatedAt: now,
				}); err != nil {
					return err
				}
				marked[key] = true
			}
		}
		return nil
	})
}

// syncCashflowAutoEntry 将未被手工修改的自动生成月度记录同步到当前预算分摊金额。
func (s *Service) syncCashflowAutoEntry(
	ctx context.Context,
	repo *repository.Repository,
	owner string,
	row *domain.LedgerCashflowEntry,
	entry *CashflowEntryView,
	item CashflowItemView,
	dek []byte,
	keyVersion int,
) error {
	if entry.Note != cashflowAutoNote {
		return nil
	}
	amount := cashflowMonthlyAllocation(item, cashflowMonthNumber(row.Month))
	if entry.AmountCents == amount {
		return nil
	}
	expect := row.Version
	row.KeyVersion = keyVersion
	row.Version = expect + 1
	row.UpdatedAt = s.nowUTC()
	if err := s.fillCashflowEntryCiphers(row, dek, amount, cashflowAutoNote); err != nil {
		return err
	}
	row.RowMAC = s.keys.RowMAC(s.cashflowEntryRow(row).Canonical())
	ok, err := repo.UpdateCashflowEntry(ctx, row, expect)
	if err != nil {
		return err
	}
	if !ok {
		return bizerr.New(bizerr.CodeConflict, "该预算项已被修改，请刷新后重试")
	}
	entry.AmountCents = amount
	entry.Version = row.Version
	entry.UpdatedAt = row.UpdatedAt
	return nil
}

// syncCashflowAutoEntriesForItem 在预算项更新后立即刷新其仍为自动生成的月度记录。
func (s *Service) syncCashflowAutoEntriesForItem(
	ctx context.Context,
	repo *repository.Repository,
	owner string,
	item CashflowItemView,
	dek []byte,
	keyVersion int,
) error {
	rows, err := repo.ListCashflowEntries(ctx, owner, item.Year)
	if err != nil {
		return err
	}
	for i := range rows {
		row := &rows[i]
		if row.ItemID != item.ID {
			continue
		}
		entry, err := s.openCashflowEntry(dek, row)
		if err != nil {
			return err
		}
		if err := s.syncCashflowAutoEntry(ctx, repo, owner, row, entry, item, dek, keyVersion); err != nil {
			return err
		}
	}
	return nil
}

// CashflowSummary 汇总某年度预算、指标与 12 个月的计划/实际。
func (s *Service) CashflowSummary(ctx context.Context, owner, year string) (*CashflowSummary, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	year = normalizeCashflowYear(year, s.now())
	items, err := s.loadCashflowItemsForYear(ctx, s.repo, owner, year)
	if err != nil {
		return nil, err
	}
	if err := s.ensureCashflowAutoEntries(ctx, owner, year, items); err != nil {
		return nil, err
	}
	itemByID := make(map[uint64]CashflowItemView, len(items))
	for i := range items {
		itemByID[items[i].ID] = items[i]
	}
	out := &CashflowSummary{Year: year, Items: items, Months: make([]CashflowMonthView, 0, 12)}
	planned := CashflowPlanned{}
	for _, item := range items {
		if item.Direction == domain.CashflowDirectionIncome {
			planned.IncomeCents += item.AnnualCents
			if item.IsPassive {
				planned.PassiveIncomeCents += item.AnnualCents
			}
			continue
		}
		planned.ExpenseCents += item.AnnualCents
		if item.ExpenseType == domain.CashflowExpenseTypeStable {
			planned.StableExpenseCents += item.AnnualCents
		}
	}
	planned.BalanceCents = planned.IncomeCents - planned.ExpenseCents
	planned.BalanceRate = ratioOrNil(planned.BalanceCents, planned.IncomeCents)
	planned.FinancialFreedom = ratioOrNil(planned.PassiveIncomeCents, planned.StableExpenseCents)
	out.Planned = planned

	incomeByMonth := splitAnnualCents(planned.IncomeCents)
	expenseByMonth := splitAnnualCents(planned.ExpenseCents)
	actualIncome := map[string]int64{}
	actualExpense := map[string]int64{}
	recordedIncome := map[string]bool{}
	recordedExpense := map[string]bool{}
	rows, err := s.repo.ListCashflowEntries(ctx, owner, year)
	if err != nil {
		return nil, err
	}
	entries := make([]CashflowEntryView, 0, len(rows))
	if len(rows) > 0 {
		dek, keyVersion, err := s.dekFor(ctx, s.repo, owner)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			entry, err := s.openCashflowEntry(dek, &rows[i])
			if err != nil {
				return nil, err
			}
			if item, ok := itemByID[entry.ItemID]; ok {
				if err := s.syncCashflowAutoEntry(ctx, s.repo, owner, &rows[i], entry, item, dek, keyVersion); err != nil {
					return nil, err
				}
			}
			if entry.Direction == domain.CashflowDirectionIncome {
				actualIncome[entry.Month] += entry.AmountCents
				recordedIncome[entry.Month] = true
			} else {
				actualExpense[entry.Month] += entry.AmountCents
				recordedExpense[entry.Month] = true
			}
			entries = append(entries, *entry)
		}
	}
	out.Entries = entries
	for i := 0; i < 12; i++ {
		month := fmt.Sprintf("%s-%02d", year, i+1)
		view := CashflowMonthView{
			Month:               month,
			PlannedIncomeCents:  incomeByMonth[i],
			PlannedExpenseCents: expenseByMonth[i],
			ActualIncomeCents:   actualIncome[month],
			ActualExpenseCents:  actualExpense[month],
		}
		view.Recorded = recordedIncome[month] || recordedExpense[month]
		out.Months = append(out.Months, view)
	}
	return out, nil
}

// CreateCashflowItem 新增预算项。
func (s *Service) CreateCashflowItem(ctx context.Context, owner, traceID string, in CashflowItemInput) (*CashflowItemView, error) {
	in.Year = normalizeCashflowYearField(in.Year, s.now())
	if err := validateCashflowItem(&in); err != nil {
		return nil, err
	}
	var view *CashflowItemView
	err := s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		count, err := tx.CountCashflowItemsByYear(ctx, owner, in.Year)
		if err != nil {
			return err
		}
		if count >= MaxCashflowItems {
			return bizerr.New(bizerr.CodeInvalidArgument, "该年度预算项数量已达上限，请先删除不用的项目")
		}
		rows, err := tx.ListCashflowItemsByYear(ctx, owner, in.Year)
		if err != nil {
			return err
		}
		sortOrder := 0
		for _, row := range rows {
			if row.Direction == in.Direction && row.SortOrder >= sortOrder {
				sortOrder = row.SortOrder + 1
			}
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		now := s.nowUTC()
		row := &domain.LedgerCashflowItem{
			OwnerRef: owner, RowUID: rowUID, Year: in.Year,
			Direction: in.Direction, Kind: in.Kind, Frequency: in.Frequency,
			ExpenseType: in.ExpenseType, IsPassive: in.IsPassive, SortOrder: sortOrder,
			KeyVersion: keyVersion, Version: 1, CreatedAt: now, UpdatedAt: now,
		}
		if err := s.fillCashflowItemCiphers(row, dek, in); err != nil {
			return err
		}
		row.RowMAC = s.keys.RowMAC(s.cashflowItemRow(row).Canonical())
		if err := tx.CreateCashflowItem(ctx, row); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "cashflow.item.create", "cashflow_item",
			strconv.FormatUint(row.ID, 10), traceID); err != nil {
			return err
		}
		view = cashflowItemView(row, in)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// UpdateCashflowItem 更新预算项（乐观锁）；所属年度不可修改。
func (s *Service) UpdateCashflowItem(ctx context.Context, owner, traceID string, id uint64, in CashflowItemUpdate) (*CashflowItemView, error) {
	var view *CashflowItemView
	err := s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetCashflowItem(ctx, owner, id)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound()
		}
		if in.Version != 0 && row.Version != in.Version {
			return bizerr.New(bizerr.CodeConflict, "该预算项已被修改，请刷新后重试")
		}
		if year := strings.TrimSpace(in.Year); year != "" && year != row.Year {
			return bizerr.New(bizerr.CodeInvalidArgument, "预算所属年度不可修改")
		}
		in.Year = row.Year
		if err := validateCashflowItem(&in.CashflowItemInput); err != nil {
			return err
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		expect := row.Version
		row.Direction = in.Direction
		row.Kind = in.Kind
		row.Frequency = in.Frequency
		row.ExpenseType = in.ExpenseType
		row.IsPassive = in.IsPassive
		row.KeyVersion = keyVersion
		row.Version = expect + 1
		row.UpdatedAt = s.nowUTC()
		if err := s.fillCashflowItemCiphers(row, dek, in.CashflowItemInput); err != nil {
			return err
		}
		row.RowMAC = s.keys.RowMAC(s.cashflowItemRow(row).Canonical())
		ok, err := tx.UpdateCashflowItem(ctx, row, expect)
		if err != nil {
			return err
		}
		if !ok {
			return bizerr.New(bizerr.CodeConflict, "该预算项已被修改，请刷新后重试")
		}
		view = cashflowItemView(row, in.CashflowItemInput)
		if err := s.syncCashflowAutoEntriesForItem(ctx, tx, owner, *view, dek, keyVersion); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "cashflow.item.update", "cashflow_item",
			strconv.FormatUint(row.ID, 10), traceID); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// DeleteCashflowItem 删除预算项（已记录的月度实际金额保留）。
func (s *Service) DeleteCashflowItem(ctx context.Context, owner, traceID string, id uint64) error {
	return s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetCashflowItem(ctx, owner, id)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound()
		}
		if err := tx.DeleteCashflowItem(ctx, owner, id); err != nil {
			return err
		}
		// 预算项删除后其月度记录一并清理，避免留下无法归属的孤儿数据。
		if err := tx.DeleteCashflowEntriesByItem(ctx, owner, id); err != nil {
			return err
		}
		if err := tx.DeleteCashflowAutoRecordsByItem(ctx, owner, id); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, owner, "cashflow.item.delete", "cashflow_item",
			strconv.FormatUint(id, 10), traceID)
	})
}

// ReorderCashflowItems 按传入顺序重排预算项。
func (s *Service) ReorderCashflowItems(ctx context.Context, owner, traceID string, ids []uint64) error {
	if len(ids) == 0 || len(ids) > MaxCashflowItems {
		return bizerr.New(bizerr.CodeInvalidArgument, "排序列表不合法")
	}
	return s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		rows, err := tx.ListCashflowItems(ctx, owner)
		if err != nil {
			return err
		}
		owned := make(map[uint64]int, len(rows))
		for i := range rows {
			owned[rows[i].ID] = i
		}
		seen := make(map[uint64]bool, len(ids))
		for i, id := range ids {
			idx, ok := owned[id]
			if !ok {
				return bizerr.New(bizerr.CodeInvalidArgument, "排序列表包含不存在的预算项")
			}
			if seen[id] {
				return bizerr.New(bizerr.CodeInvalidArgument, "排序列表存在重复的预算项")
			}
			seen[id] = true
			rows[idx].SortOrder = i
			rows[idx].RowMAC = s.keys.RowMAC(s.cashflowItemRow(&rows[idx]).Canonical())
		}
		changed := make([]domain.LedgerCashflowItem, 0, len(ids))
		for _, id := range ids {
			changed = append(changed, rows[owned[id]])
		}
		if err := tx.ReorderCashflowItems(ctx, owner, changed); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, owner, "cashflow.item.reorder", "cashflow_item", owner[:8], traceID)
	})
}

// cashflowMonthSaveItem 整月保存时的项目金额（内部统一结构）。
type cashflowMonthSaveItem struct {
	itemID      uint64
	amountCents int64
}

// SaveCashflowIncomeMonth 批量修正某月各收入项目的金额；金额可为 0，保存后覆盖该月记录。
func (s *Service) SaveCashflowIncomeMonth(ctx context.Context, owner, traceID, month string, in CashflowIncomeMonthInput) ([]CashflowEntryView, error) {
	items := make([]cashflowMonthSaveItem, 0, len(in.Items))
	for _, item := range in.Items {
		items = append(items, cashflowMonthSaveItem{itemID: item.ItemID, amountCents: item.AmountCents})
	}
	return s.saveCashflowMonth(ctx, owner, traceID, month, domain.CashflowDirectionIncome, "收入", "cashflow.income.save", items)
}

// SaveCashflowExpenseMonth 批量修正某月各支出项目的金额；金额可为 0，保存后覆盖该月记录。
// 历史同月同项目的多笔支出记录会合并为一条，后续以整月保存结果为准。
func (s *Service) SaveCashflowExpenseMonth(ctx context.Context, owner, traceID, month string, in CashflowExpenseMonthInput) ([]CashflowEntryView, error) {
	items := make([]cashflowMonthSaveItem, 0, len(in.Items))
	for _, item := range in.Items {
		items = append(items, cashflowMonthSaveItem{itemID: item.ItemID, amountCents: item.AmountCents})
	}
	return s.saveCashflowMonth(ctx, owner, traceID, month, domain.CashflowDirectionExpense, "支出", "cashflow.expense.save", items)
}

// saveCashflowMonth 按收支方向批量覆盖某月各项目的金额（每项目每月至多保留一条记录）。
func (s *Service) saveCashflowMonth(ctx context.Context, owner, traceID, month, direction, label, auditAction string, items []cashflowMonthSaveItem) ([]CashflowEntryView, error) {
	month = strings.TrimSpace(month)
	if err := validateCashflowMonth(month, s.now()); err != nil {
		return nil, err
	}
	if len(items) == 0 || len(items) > MaxCashflowItems {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, label+"项目列表不合法")
	}
	out := make([]CashflowEntryView, 0, len(items))
	err := s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		rows, err := tx.ListCashflowItemsByYear(ctx, owner, month[:4])
		if err != nil {
			return err
		}
		owned := make(map[uint64]bool, len(rows))
		for i := range rows {
			if rows[i].Direction == direction {
				owned[rows[i].ID] = true
			}
		}
		seen := make(map[uint64]bool, len(items))
		for _, item := range items {
			if !owned[item.itemID] {
				return bizerr.New(bizerr.CodeInvalidArgument, label+"项目不存在或不属于该年度")
			}
			if seen[item.itemID] {
				return bizerr.New(bizerr.CodeInvalidArgument, label+"项目重复")
			}
			seen[item.itemID] = true
			if item.amountCents < 0 || item.amountCents > MaxAmountCents {
				return bizerr.New(bizerr.CodeInvalidArgument, "金额需在 0~1 亿元之间")
			}
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		existingRows, err := tx.ListCashflowEntries(ctx, owner, month[:4])
		if err != nil {
			return err
		}
		grouped := make(map[string][]domain.LedgerCashflowEntry, len(existingRows))
		for _, row := range existingRows {
			key := cashflowAutoKey(row.ItemID, row.Month)
			grouped[key] = append(grouped[key], row)
		}
		now := s.nowUTC()
		for _, item := range items {
			group := grouped[cashflowAutoKey(item.itemID, month)]
			if len(group) == 0 {
				rowUID, err := security.NewRowUID()
				if err != nil {
					return err
				}
				row := &domain.LedgerCashflowEntry{
					OwnerRef: owner, RowUID: rowUID, ItemID: item.itemID,
					Direction: direction, Month: month,
					KeyVersion: keyVersion, Version: 1, CreatedAt: now, UpdatedAt: now,
				}
				if err := s.fillCashflowEntryCiphers(row, dek, item.amountCents, ""); err != nil {
					return err
				}
				row.RowMAC = s.keys.RowMAC(s.cashflowEntryRow(row).Canonical())
				if err := tx.CreateCashflowEntry(ctx, row); err != nil {
					return err
				}
				out = append(out, *cashflowEntryView(row, item.amountCents, ""))
				continue
			}
			row := group[0]
			expect := row.Version
			row.KeyVersion = keyVersion
			row.Version = expect + 1
			row.UpdatedAt = now
			// 手工修改后清除自动生成标记，后续预算变化不再覆盖该记录。
			if err := s.fillCashflowEntryCiphers(&row, dek, item.amountCents, ""); err != nil {
				return err
			}
			row.RowMAC = s.keys.RowMAC(s.cashflowEntryRow(&row).Canonical())
			ok, err := tx.UpdateCashflowEntry(ctx, &row, expect)
			if err != nil {
				return err
			}
			if !ok {
				return bizerr.New(bizerr.CodeConflict, "该月"+label+"已被修改，请刷新后重试")
			}
			for i := 1; i < len(group); i++ {
				if err := tx.DeleteCashflowEntry(ctx, owner, group[i].ID); err != nil {
					return err
				}
			}
			out = append(out, *cashflowEntryView(&row, item.amountCents, ""))
		}
		return tx.AppendAudit(ctx, owner, auditAction, "cashflow_month", month, traceID)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CreateCashflowEntry 为某预算项新增一条月度记录（支出可同日多笔）。
func (s *Service) CreateCashflowEntry(ctx context.Context, owner, traceID string, itemID uint64, in CashflowEntryInput) (*CashflowEntryView, error) {
	month := strings.TrimSpace(in.Month)
	if err := validateCashflowMonth(month, s.now()); err != nil {
		return nil, err
	}
	if in.AmountCents < 0 || in.AmountCents > MaxAmountCents {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "金额需在 0~1 亿元之间")
	}
	note, err := normalizeCashflowNote(in.Note)
	if err != nil {
		return nil, err
	}
	var out *CashflowEntryView
	err = s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		item, err := tx.GetCashflowItem(ctx, owner, itemID)
		if err != nil {
			return err
		}
		if item == nil {
			return notFound()
		}
		if month[:4] != item.Year {
			return bizerr.New(bizerr.CodeInvalidArgument, "记录月份与预算所属年度不一致")
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		now := s.nowUTC()
		row := &domain.LedgerCashflowEntry{
			OwnerRef: owner, RowUID: rowUID, ItemID: item.ID, Direction: item.Direction,
			Month: month, KeyVersion: keyVersion, Version: 1, CreatedAt: now, UpdatedAt: now,
		}
		if err := s.fillCashflowEntryCiphers(row, dek, in.AmountCents, note); err != nil {
			return err
		}
		row.RowMAC = s.keys.RowMAC(s.cashflowEntryRow(row).Canonical())
		if err := tx.CreateCashflowEntry(ctx, row); err != nil {
			return err
		}
		target := strconv.FormatUint(row.ID, 10)
		if err := tx.AppendAudit(ctx, owner, "cashflow.entry.create", "cashflow_entry", target, traceID); err != nil {
			return err
		}
		out = cashflowEntryView(row, in.AmountCents, note)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateCashflowEntry 修正一条月度记录（乐观锁）。
func (s *Service) UpdateCashflowEntry(ctx context.Context, owner, traceID string, entryID uint64, in CashflowEntryInput) (*CashflowEntryView, error) {
	month := strings.TrimSpace(in.Month)
	if err := validateCashflowMonth(month, s.now()); err != nil {
		return nil, err
	}
	if in.AmountCents < 0 || in.AmountCents > MaxAmountCents {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "金额需在 0~1 亿元之间")
	}
	note, err := normalizeCashflowNote(in.Note)
	if err != nil {
		return nil, err
	}
	// 手动修改后不再保留自动生成标记，实际记录以用户修改结果为准。
	if note == cashflowAutoNote {
		note = ""
	}
	var out *CashflowEntryView
	err = s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetCashflowEntry(ctx, owner, entryID)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound()
		}
		if in.Version != 0 && row.Version != in.Version {
			return bizerr.New(bizerr.CodeConflict, "该记录已被修改，请刷新后重试")
		}
		item, err := tx.GetCashflowItem(ctx, owner, row.ItemID)
		if err != nil {
			return err
		}
		if item == nil {
			return notFound()
		}
		if month[:4] != item.Year {
			return bizerr.New(bizerr.CodeInvalidArgument, "记录月份与预算所属年度不一致")
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		expect := row.Version
		row.Month = month
		row.KeyVersion = keyVersion
		row.Version = expect + 1
		row.UpdatedAt = s.nowUTC()
		if err := s.fillCashflowEntryCiphers(row, dek, in.AmountCents, note); err != nil {
			return err
		}
		row.RowMAC = s.keys.RowMAC(s.cashflowEntryRow(row).Canonical())
		ok, err := tx.UpdateCashflowEntry(ctx, row, expect)
		if err != nil {
			return err
		}
		if !ok {
			return bizerr.New(bizerr.CodeConflict, "该记录已被修改，请刷新后重试")
		}
		target := strconv.FormatUint(row.ID, 10)
		if err := tx.AppendAudit(ctx, owner, "cashflow.entry.update", "cashflow_entry", target, traceID); err != nil {
			return err
		}
		out = cashflowEntryView(row, in.AmountCents, note)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// DeleteCashflowEntry 删除一条月度记录。
func (s *Service) DeleteCashflowEntry(ctx context.Context, owner, traceID string, entryID uint64) error {
	return s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetCashflowEntry(ctx, owner, entryID)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound()
		}
		if err := tx.DeleteCashflowEntry(ctx, owner, entryID); err != nil {
			return err
		}
		target := strconv.FormatUint(entryID, 10)
		return tx.AppendAudit(ctx, owner, "cashflow.entry.delete", "cashflow_entry", target, traceID)
	})
}

// normalizeCashflowNote 校验并归一化备注；不允许直接标识信息。
func normalizeCashflowNote(raw string) (string, error) {
	note := strings.TrimSpace(raw)
	if len([]rune(note)) > MaxNoteLen {
		return "", bizerr.New(bizerr.CodeInvalidArgument, "备注不超过 200 个字符")
	}
	if hit := containsDirectIdentifier(note); hit != "" {
		return "", bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
	}
	return note, nil
}

// loadCashflowItems 读取并解密全部年度的预算项（导出用）。
func (s *Service) loadCashflowItems(ctx context.Context, repo *repository.Repository, owner string) ([]CashflowItemView, error) {
	rows, err := repo.ListCashflowItems(ctx, owner)
	if err != nil {
		return nil, err
	}
	return s.decryptCashflowItems(ctx, repo, owner, rows)
}

// loadCashflowItemsForYear 读取并解密指定年度的预算项。
func (s *Service) loadCashflowItemsForYear(ctx context.Context, repo *repository.Repository, owner, year string) ([]CashflowItemView, error) {
	rows, err := repo.ListCashflowItemsByYear(ctx, owner, year)
	if err != nil {
		return nil, err
	}
	return s.decryptCashflowItems(ctx, repo, owner, rows)
}

func (s *Service) decryptCashflowItems(
	ctx context.Context,
	repo *repository.Repository,
	owner string,
	rows []domain.LedgerCashflowItem,
) ([]CashflowItemView, error) {
	out := make([]CashflowItemView, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	dek, _, err := s.dekFor(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		view, err := s.openCashflowItem(dek, &rows[i])
		if err != nil {
			return nil, err
		}
		out = append(out, *view)
	}
	return out, nil
}

// loadAllCashflowEntries 读取全部年度的项目级月度记录（导出用）。
func (s *Service) loadAllCashflowEntries(ctx context.Context, repo *repository.Repository, owner string) ([]CashflowEntryView, error) {
	rows, err := repo.ListAllCashflowEntries(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := make([]CashflowEntryView, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	dek, _, err := s.dekFor(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		view, err := s.openCashflowEntry(dek, &rows[i])
		if err != nil {
			return nil, err
		}
		out = append(out, *view)
	}
	return out, nil
}

// openCashflowItem 校验行 MAC 后解密预算项。
func (s *Service) openCashflowItem(dek []byte, row *domain.LedgerCashflowItem) (*CashflowItemView, error) {
	if !s.keys.VerifyCashflowItemMAC(s.cashflowItemRow(row), row.RowMAC) {
		return nil, bizerr.New(bizerr.CodeInternal, "数据完整性校验失败")
	}
	name, err := s.openCashflowField(dek, row.OwnerRef, row.RowUID, row.NameCipher, "name")
	if err != nil {
		return nil, err
	}
	amountRaw, err := s.openCashflowField(dek, row.OwnerRef, row.RowUID, row.AmountCipher, "amount")
	if err != nil {
		return nil, err
	}
	amount, err := strconv.ParseInt(amountRaw, 10, 64)
	if err != nil {
		return nil, bizerr.New(bizerr.CodeInternal, "数据格式损坏")
	}
	in := CashflowItemInput{
		Year: row.Year, Direction: row.Direction, Kind: row.Kind, Name: name, AmountCents: amount,
		Frequency: row.Frequency, ExpenseType: row.ExpenseType, IsPassive: row.IsPassive,
	}
	view := cashflowItemView(row, in)
	return view, nil
}

// openCashflowEntry 校验行 MAC 后解密项目级月度记录。
func (s *Service) openCashflowEntry(dek []byte, row *domain.LedgerCashflowEntry) (*CashflowEntryView, error) {
	if !s.keys.VerifyCashflowEntryMAC(s.cashflowEntryRow(row), row.RowMAC) {
		return nil, bizerr.New(bizerr.CodeInternal, "数据完整性校验失败")
	}
	amountRaw, err := s.openCashflowField(dek, row.OwnerRef, row.RowUID, row.AmountCipher, "amount")
	if err != nil {
		return nil, err
	}
	note, err := s.openCashflowField(dek, row.OwnerRef, row.RowUID, row.NoteCipher, "note")
	if err != nil {
		return nil, err
	}
	amount, err := strconv.ParseInt(amountRaw, 10, 64)
	if err != nil {
		return nil, bizerr.New(bizerr.CodeInternal, "数据格式损坏")
	}
	return cashflowEntryView(row, amount, note), nil
}

func (s *Service) openCashflowField(dek []byte, owner, rowUID string, cipher []byte, field string) (string, error) {
	plain, err := s.keys.Open(dek, cipher, security.BuildAAD(owner, rowUID, field))
	if err != nil {
		return "", bizerr.New(bizerr.CodeInternal, "数据解密失败")
	}
	return string(plain), nil
}

// fillCashflowItemCiphers 加密预算项名称与每期金额。
func (s *Service) fillCashflowItemCiphers(row *domain.LedgerCashflowItem, dek []byte, in CashflowItemInput) error {
	seal := func(plain, field string) ([]byte, error) {
		return s.keys.Seal(dek, []byte(plain), security.BuildAAD(row.OwnerRef, row.RowUID, field))
	}
	var err error
	if row.NameCipher, err = seal(strings.TrimSpace(in.Name), "name"); err != nil {
		return err
	}
	row.AmountCipher, err = seal(strconv.FormatInt(in.AmountCents, 10), "amount")
	return err
}

// fillCashflowEntryCiphers 加密月度记录金额与备注。
func (s *Service) fillCashflowEntryCiphers(row *domain.LedgerCashflowEntry, dek []byte, amountCents int64, note string) error {
	seal := func(plain, field string) ([]byte, error) {
		return s.keys.Seal(dek, []byte(plain), security.BuildAAD(row.OwnerRef, row.RowUID, field))
	}
	var err error
	if row.AmountCipher, err = seal(strconv.FormatInt(amountCents, 10), "amount"); err != nil {
		return err
	}
	row.NoteCipher, err = seal(note, "note")
	return err
}

func (s *Service) cashflowItemRow(row *domain.LedgerCashflowItem) security.CashflowItemRow {
	return security.CashflowItemRow{
		OwnerRef: row.OwnerRef, RowUID: row.RowUID, Year: row.Year,
		Direction: row.Direction, Kind: row.Kind, Frequency: row.Frequency,
		ExpenseType: row.ExpenseType, IsPassive: row.IsPassive, SortOrder: row.SortOrder,
		KeyVersion: row.KeyVersion, Version: row.Version, UpdatedAt: row.UpdatedAt,
		NameCipher: row.NameCipher, AmountCipher: row.AmountCipher,
	}
}

func (s *Service) cashflowEntryRow(row *domain.LedgerCashflowEntry) security.CashflowEntryRow {
	return security.CashflowEntryRow{
		OwnerRef: row.OwnerRef, RowUID: row.RowUID, ItemID: row.ItemID,
		Direction: row.Direction, Month: row.Month,
		KeyVersion: row.KeyVersion, Version: row.Version, UpdatedAt: row.UpdatedAt,
		AmountCipher: row.AmountCipher, NoteCipher: row.NoteCipher,
	}
}

// cashflowEntryView 组装解密后的月度记录视图。
func cashflowEntryView(row *domain.LedgerCashflowEntry, amountCents int64, note string) *CashflowEntryView {
	return &CashflowEntryView{
		ID: row.ID, ItemID: row.ItemID, Direction: row.Direction, Month: row.Month,
		AmountCents: amountCents, Note: note, Version: row.Version, UpdatedAt: row.UpdatedAt,
	}
}

func cashflowItemView(row *domain.LedgerCashflowItem, in CashflowItemInput) *CashflowItemView {
	kindMeta := domain.CashflowKindMetaByKey(row.Direction, row.Kind)
	icon := ""
	if kindMeta != nil {
		icon = kindMeta.Icon
	}
	return &CashflowItemView{
		ID: row.ID, Year: row.Year, Direction: row.Direction, Kind: row.Kind,
		KindLabel: domain.CashflowKindLabel(row.Kind), Icon: icon,
		Name: in.Name, AmountCents: in.AmountCents,
		Frequency: row.Frequency, FrequencyLabel: cashflowFrequencyLabel(row.Frequency),
		AnnualCents: domain.CashflowAnnualCents(in.AmountCents, row.Frequency),
		ExpenseType: row.ExpenseType, ExpenseTypeLabel: cashflowExpenseTypeLabel(row.ExpenseType),
		IsPassive: row.IsPassive, SortOrder: row.SortOrder,
		Version: row.Version, UpdatedAt: row.UpdatedAt,
	}
}

// validateCashflowItem 校验并归一化预算项输入。
func validateCashflowItem(in *CashflowItemInput) error {
	in.Year = strings.TrimSpace(in.Year)
	if err := validateCashflowYear(in.Year); err != nil {
		return err
	}
	in.Direction = strings.TrimSpace(in.Direction)
	in.Kind = strings.TrimSpace(in.Kind)
	in.Frequency = strings.TrimSpace(in.Frequency)
	in.ExpenseType = strings.TrimSpace(in.ExpenseType)
	if in.Direction != domain.CashflowDirectionIncome && in.Direction != domain.CashflowDirectionExpense {
		return bizerr.New(bizerr.CodeInvalidArgument, "收支类型不合法")
	}
	kind := domain.CashflowKindMetaByKey(in.Direction, in.Kind)
	if kind == nil {
		return bizerr.New(bizerr.CodeInvalidArgument, "收支子类与收支类型不匹配")
	}
	if domain.CashflowFrequencyMonths(in.Frequency) == 0 {
		return bizerr.New(bizerr.CodeInvalidArgument, "请选择有效的收支频率")
	}
	if in.Direction == domain.CashflowDirectionExpense {
		if !cashflowExpenseTypeValid(in.ExpenseType) {
			return bizerr.New(bizerr.CodeInvalidArgument, "请选择支出类型")
		}
		in.IsPassive = false
	} else {
		in.ExpenseType = ""
		if !kind.AllowsPassive && !kind.DefaultPassive {
			in.IsPassive = false
		}
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return bizerr.New(bizerr.CodeInvalidArgument, "请填写项目名称")
	}
	if len([]rune(in.Name)) > MaxNameLen {
		return bizerr.New(bizerr.CodeInvalidArgument, "项目名称不超过 64 个字符")
	}
	if hit := containsDirectIdentifier(in.Name); hit != "" {
		return bizerr.New(bizerr.CodeInvalidArgument, "请勿在名称中填写证件号、银行卡号或手机号（"+hit+"）")
	}
	if in.AmountCents < 0 || in.AmountCents > MaxAmountCents {
		return bizerr.New(bizerr.CodeInvalidArgument, "金额需在 0~1 亿元之间")
	}
	// 支出预算允许为 0（表示该项不预留预算），收入仍须大于 0。
	if in.Direction == domain.CashflowDirectionIncome && in.AmountCents == 0 {
		return bizerr.New(bizerr.CodeInvalidArgument, "金额需大于 0 且不超过 1 亿元")
	}
	return nil
}

func validateCashflowMonth(month string, now time.Time) error {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return bizerr.New(bizerr.CodeInvalidArgument, "月份格式应为 YYYY-MM")
	}
	if t.Year() < 2000 || t.Year() > 2100 {
		return bizerr.New(bizerr.CodeInvalidArgument, "月份需在 2000~2100 年之间")
	}
	if month > now.Format("2006-01") {
		return bizerr.New(bizerr.CodeInvalidArgument, "未来月份暂不可记录")
	}
	return nil
}

// validateCashflowYear 校验预算所属年度（YYYY，2000~2100）。
func validateCashflowYear(year string) error {
	if len(year) != 4 {
		return bizerr.New(bizerr.CodeInvalidArgument, "年度格式应为 YYYY")
	}
	n, err := strconv.Atoi(year)
	if err != nil || n < 2000 || n > 2100 {
		return bizerr.New(bizerr.CodeInvalidArgument, "年度需在 2000~2100 年之间")
	}
	return nil
}

// normalizeCashflowYearField 创建预算项时留空默认当前年度。
func normalizeCashflowYearField(raw string, now time.Time) string {
	year := strings.TrimSpace(raw)
	if year == "" {
		return now.Format("2006")
	}
	return year
}

// BackfillCashflowItemYears 把年维度上线前的历史预算项归入指定年度并重算行 MAC。
//
// 旧行没有 Year 字段，归入当前年度后按新 canonical（含年度）重算 MAC；
// 该迁移必须在服务开始处理请求前执行，避免旧 MAC 与新算法并存。
func (s *Service) BackfillCashflowItemYears(ctx context.Context, year string) (int, error) {
	if validateCashflowYear(strings.TrimSpace(year)) != nil {
		year = s.now().Format("2006")
	}
	year = strings.TrimSpace(year)
	rows, err := s.repo.ListCashflowItemsWithoutYear(ctx)
	if err != nil {
		return 0, err
	}
	done := 0
	for i := range rows {
		row := &rows[i]
		row.Year = year
		row.RowMAC = s.keys.RowMAC(s.cashflowItemRow(row).Canonical())
		updated, err := s.repo.UpdateCashflowItemYear(ctx, row)
		if err != nil {
			return done, err
		}
		if updated {
			done++
		}
	}
	return done, nil
}

// splitAnnualCents 把年度金额平均分摊到 12 个月，余数补到 12 月。
func splitAnnualCents(annual int64) [12]int64 {
	var out [12]int64
	if annual == 0 {
		return out
	}
	base := annual / 12
	remainder := annual % 12
	for i := range out {
		out[i] = base
	}
	out[11] += remainder
	return out
}

func normalizeCashflowYear(year string, now time.Time) string {
	year = strings.TrimSpace(year)
	if len(year) != 4 {
		return now.Format("2006")
	}
	if _, err := strconv.Atoi(year); err != nil {
		return now.Format("2006")
	}
	return year
}

func cashflowFrequencyLabel(key string) string {
	for _, item := range domain.LedgerCashflowMeta().Frequencies {
		if item.Key == key {
			return item.Label
		}
	}
	return key
}

func cashflowExpenseTypeLabel(key string) string {
	if key == "" {
		return ""
	}
	for _, item := range domain.LedgerCashflowMeta().ExpenseTypes {
		if item.Key == key {
			return item.Label
		}
	}
	return key
}

func cashflowExpenseTypeValid(key string) bool {
	for _, item := range domain.LedgerCashflowMeta().ExpenseTypes {
		if item.Key == key {
			return true
		}
	}
	return false
}

// ratioOrNil 返回 numerator / denominator；分母非正时返回 nil。
func ratioOrNil(numerator, denominator int64) *float64 {
	if denominator <= 0 {
		return nil
	}
	value := float64(numerator) / float64(denominator)
	return &value
}
