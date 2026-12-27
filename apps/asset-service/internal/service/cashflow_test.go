package service

import (
	"context"
	"testing"
	"time"

	"peak/libs/domain"
	bizerr "peak/libs/errors"
)

func fixedCashflowNow(svc *Service, value string) {
	t, err := time.ParseInLocation("2006-01-02 15:04", value, time.UTC)
	if err != nil {
		panic(err)
	}
	svc.now = func() time.Time { return t }
}

func createFlowItem(t *testing.T, svc *Service, ctx context.Context, owner string, in CashflowItemInput) *CashflowItemView {
	t.Helper()
	view, err := svc.CreateCashflowItem(ctx, owner, "trace", in)
	if err != nil {
		t.Fatalf("create cashflow item %s/%s: %v", in.Direction, in.Kind, err)
	}
	return view
}

func TestCashflowSummaryMetrics(t *testing.T) {
	svc, _ := newService(t)
	svc.opts.MaxItems = 200
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx, owner := consented(t, svc)

	// 工资按年 24,000；收租按月 3,000（被动）；房贷按月 5,000（固定）。
	createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Name: "工资酬劳", AmountCents: 2_400_000, Frequency: domain.CashflowFrequencyYearly,
	})
	createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindRentIncome,
		Name: "房租收入", AmountCents: 300_000, Frequency: domain.CashflowFrequencyMonthly,
		IsPassive: true,
	})
	createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
		Name: "房贷", AmountCents: 500_000, Frequency: domain.CashflowFrequencyMonthly,
		ExpenseType: domain.CashflowExpenseTypeStable,
	})

	summary, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	// 收入 2,400,000 + 3,600,000 = 6,000,000；支出 6,000,000。
	if summary.Planned.IncomeCents != 6_000_000 || summary.Planned.ExpenseCents != 6_000_000 {
		t.Fatalf("planned = %+v", summary.Planned)
	}
	if summary.Planned.BalanceCents != 0 || summary.Planned.BalanceRate == nil || *summary.Planned.BalanceRate != 0 {
		t.Fatalf("balance = %+v", summary.Planned)
	}
	if summary.Planned.PassiveIncomeCents != 3_600_000 || summary.Planned.StableExpenseCents != 6_000_000 {
		t.Fatalf("passive/stable = %+v", summary.Planned)
	}
	if summary.Planned.FinancialFreedom == nil || *summary.Planned.FinancialFreedom-0.6 > 1e-9 {
		t.Fatalf("financial freedom = %v", summary.Planned.FinancialFreedom)
	}
	if len(summary.Months) != 12 || summary.Months[0].PlannedIncomeCents != 500_000 ||
		summary.Months[0].PlannedExpenseCents != 500_000 {
		t.Fatalf("months = %+v", summary.Months)
	}
	if summary.Items[0].AnnualCents != 2_400_000 || summary.Items[0].FrequencyLabel != "每年" {
		t.Fatalf("item = %+v", summary.Items[0])
	}
}

func TestCashflowFinancialFreedomUsesStableExpense(t *testing.T) {
	svc, _ := newService(t)
	svc.opts.MaxItems = 200
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx, owner := consented(t, svc)

	createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindCustomIncome,
		Name: "利息", AmountCents: 100_000, Frequency: domain.CashflowFrequencyMonthly, IsPassive: true,
	})
	createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
		Name: "房贷", AmountCents: 100_000, Frequency: domain.CashflowFrequencyMonthly,
		ExpenseType: domain.CashflowExpenseTypeStable,
	})
	createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindCustomExpense,
		Name: "旅行", AmountCents: 900_000, Frequency: domain.CashflowFrequencyYearly,
		ExpenseType: domain.CashflowExpenseTypeFlexible,
	})

	summary, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	// 被动 1,200,000 ÷ 固定支出 1,200,000 = 1.0；弹性支出不进入分母。
	if summary.Planned.FinancialFreedom == nil || *summary.Planned.FinancialFreedom != 1 {
		t.Fatalf("financial freedom = %v", summary.Planned.FinancialFreedom)
	}
	if summary.Planned.StableExpenseCents != 1_200_000 {
		t.Fatalf("stable expense = %d", summary.Planned.StableExpenseCents)
	}
}

func TestCashflowItemValidationAndDuplicates(t *testing.T) {
	svc, _ := newService(t)
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx, owner := consented(t, svc)

	cases := []CashflowItemInput{
		{Direction: "unknown", Kind: domain.CashflowKindSalary, Name: "x", AmountCents: 100, Frequency: domain.CashflowFrequencyMonthly},
		{Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindSalary, Name: "x", AmountCents: 100, Frequency: domain.CashflowFrequencyMonthly},
		{Direction: domain.CashflowDirectionIncome, Kind: "unknown_kind", Name: "x", AmountCents: 100, Frequency: domain.CashflowFrequencyMonthly},
		{Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary, Name: "x", AmountCents: 100, Frequency: "weekly"},
		{Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage, Name: "x", AmountCents: 100, Frequency: domain.CashflowFrequencyMonthly},
		{Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage, Name: "x", AmountCents: -1, Frequency: domain.CashflowFrequencyMonthly, ExpenseType: domain.CashflowExpenseTypeStable},
		{Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary, Name: "x", AmountCents: 0, Frequency: domain.CashflowFrequencyMonthly},
		{Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary, Name: "", AmountCents: 100, Frequency: domain.CashflowFrequencyMonthly},
		{Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary, Name: "联系 13800001234", AmountCents: 100, Frequency: domain.CashflowFrequencyMonthly},
	}
	for i, in := range cases {
		if _, err := svc.CreateCashflowItem(ctx, owner, "trace", in); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("case %d err = %v, want invalid argument", i, err)
		}
	}

	// 同一子类允许添加多个项目，名称可改。
	createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
		Name: "房贷-商贷", AmountCents: 300_000, Frequency: domain.CashflowFrequencyMonthly,
		ExpenseType: domain.CashflowExpenseTypeStable,
	})
	createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
		Name: "房贷-公积金", AmountCents: 200_000, Frequency: domain.CashflowFrequencyMonthly,
		ExpenseType: domain.CashflowExpenseTypeStable,
	})
	summary, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if len(summary.Items) != 2 || summary.Planned.ExpenseCents != 6_000_000 {
		t.Fatalf("summary = %+v", summary)
	}

	// 支出预算金额允许为 0（新建与修改），年度金额也为 0。
	zero := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
		Name: "零预算房贷", AmountCents: 0, Frequency: domain.CashflowFrequencyYearly,
		ExpenseType: domain.CashflowExpenseTypeStable,
	})
	if zero.AmountCents != 0 || zero.AnnualCents != 0 {
		t.Fatalf("zero expense item = %+v", zero)
	}
	updated, err := svc.UpdateCashflowItem(ctx, owner, "trace", zero.ID, CashflowItemUpdate{
		CashflowItemInput: CashflowItemInput{
			Year: zero.Year, Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
			Name: "零预算房贷", AmountCents: 0, Frequency: domain.CashflowFrequencyMonthly,
			ExpenseType: domain.CashflowExpenseTypeStable,
		},
		Version: zero.Version,
	})
	if err != nil {
		t.Fatalf("update zero expense: %v", err)
	}
	if updated.AmountCents != 0 || updated.AnnualCents != 0 {
		t.Fatalf("updated zero expense = %+v", updated)
	}
}

func TestCashflowIncomeMonthRecords(t *testing.T) {
	svc, _ := newService(t)
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx, owner := consented(t, svc)

	salary := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Name: "工资", AmountCents: 2_400_000, Frequency: domain.CashflowFrequencyYearly,
	})
	rent := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindRentIncome,
		Name: "房租", AmountCents: 300_000, Frequency: domain.CashflowFrequencyMonthly, IsPassive: true,
	})
	mortgage := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
		Name: "房贷", AmountCents: 500_000, Frequency: domain.CashflowFrequencyMonthly,
		ExpenseType: domain.CashflowExpenseTypeStable,
	})

	// 一次保存整月收入：按项目各一条记录。
	if _, err := svc.SaveCashflowIncomeMonth(ctx, owner, "trace", "2026-01", CashflowIncomeMonthInput{Items: []CashflowIncomeMonthItem{
		{ItemID: salary.ID, AmountCents: 200_000},
		{ItemID: rent.ID, AmountCents: 300_000},
	}}); err != nil {
		t.Fatalf("save january income: %v", err)
	}
	summary, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if !summary.Months[0].Recorded || summary.Months[0].ActualIncomeCents != 500_000 {
		t.Fatalf("january = %+v", summary.Months[0])
	}
	// 1 月两个收入项已手工记录；2、3 月收入与三个月的房贷由预算自动补齐。
	if len(summary.Entries) != 9 {
		t.Fatalf("entries = %+v", summary.Entries)
	}

	// 只修正其中一个项目：记录版本递增，月合计随之变化。
	entries, err := svc.SaveCashflowIncomeMonth(ctx, owner, "trace", "2026-01", CashflowIncomeMonthInput{Items: []CashflowIncomeMonthItem{
		{ItemID: salary.ID, AmountCents: 250_000},
	}})
	if err != nil {
		t.Fatalf("fix salary: %v", err)
	}
	if len(entries) != 1 || entries[0].Version != 2 || entries[0].ItemID != salary.ID {
		t.Fatalf("fixed entry = %+v", entries)
	}
	summary, err = svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary again: %v", err)
	}
	if summary.Months[0].ActualIncomeCents != 550_000 {
		t.Fatalf("january total = %+v", summary.Months[0])
	}

	// 金额为 0 按 0 元保留该项目该月记录，不再回退到预算默认值。
	if _, err = svc.SaveCashflowIncomeMonth(ctx, owner, "trace", "2026-01", CashflowIncomeMonthInput{Items: []CashflowIncomeMonthItem{
		{ItemID: rent.ID, AmountCents: 0},
	}}); err != nil {
		t.Fatalf("zero rent: %v", err)
	}
	summary, err = svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after zero rent: %v", err)
	}
	if summary.Months[0].ActualIncomeCents != 250_000 || len(summary.Entries) != 9 {
		t.Fatalf("after zero rent = months %+v entries %+v", summary.Months[0], summary.Entries)
	}
	foundZeroRent := false
	for _, entry := range summary.Entries {
		if entry.ItemID == rent.ID && entry.Month == "2026-01" {
			foundZeroRent = true
			if entry.AmountCents != 0 || entry.Note != "" {
				t.Fatalf("zero rent entry = %+v", entry)
			}
		}
	}
	if !foundZeroRent {
		t.Fatalf("zero rent entry missing: %+v", summary.Entries)
	}

	// 全部收入项改为 0 后，该月仍视为已记录且合计为 0，后续加载不恢复预算金额。
	if _, err = svc.SaveCashflowIncomeMonth(ctx, owner, "trace", "2026-01", CashflowIncomeMonthInput{Items: []CashflowIncomeMonthItem{
		{ItemID: salary.ID, AmountCents: 0},
	}}); err != nil {
		t.Fatalf("zero salary: %v", err)
	}
	summary, err = svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after zero salary: %v", err)
	}
	if !summary.Months[0].Recorded || summary.Months[0].ActualIncomeCents != 0 || len(summary.Entries) != 9 {
		t.Fatalf("after zero salary = months %+v entries %+v", summary.Months[0], summary.Entries)
	}

	// 未来月份、非法月份、未知/重复/支出项目、负数金额均拒绝。
	badCases := []struct {
		name  string
		month string
		items []CashflowIncomeMonthItem
	}{
		{"future", "2026-04", []CashflowIncomeMonthItem{{ItemID: salary.ID, AmountCents: 100}}},
		{"bad month", "2026-3", []CashflowIncomeMonthItem{{ItemID: salary.ID, AmountCents: 100}}},
		{"unknown item", "2026-03", []CashflowIncomeMonthItem{{ItemID: 9999, AmountCents: 100}}},
		{"duplicate item", "2026-03", []CashflowIncomeMonthItem{{ItemID: salary.ID, AmountCents: 100}, {ItemID: salary.ID, AmountCents: 200}}},
		{"expense item", "2026-03", []CashflowIncomeMonthItem{{ItemID: mortgage.ID, AmountCents: 100}}},
		{"negative", "2026-03", []CashflowIncomeMonthItem{{ItemID: salary.ID, AmountCents: -1}}},
		{"empty", "2026-03", nil},
	}
	for _, tc := range badCases {
		if _, err := svc.SaveCashflowIncomeMonth(ctx, owner, "trace", tc.month, CashflowIncomeMonthInput{Items: tc.items}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("%s err = %v", tc.name, err)
		}
	}
}

func TestCashflowExpenseMonthRecords(t *testing.T) {
	svc, _ := newService(t)
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx, owner := consented(t, svc)

	salary := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Name: "工资", AmountCents: 2_400_000, Frequency: domain.CashflowFrequencyYearly,
	})
	mortgage := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
		Name: "房贷", AmountCents: 500_000, Frequency: domain.CashflowFrequencyMonthly,
		ExpenseType: domain.CashflowExpenseTypeStable,
	})
	property := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindCustomExpense,
		Name: "物业费", AmountCents: 1_200_000, Frequency: domain.CashflowFrequencyYearly,
		ExpenseType: domain.CashflowExpenseTypeOther,
	})

	// 一次保存整月支出：按项目各一条记录。
	entries, err := svc.SaveCashflowExpenseMonth(ctx, owner, "trace", "2026-01", CashflowExpenseMonthInput{Items: []CashflowExpenseMonthItem{
		{ItemID: mortgage.ID, AmountCents: 450_000},
		{ItemID: property.ID, AmountCents: 100_000},
	}})
	if err != nil {
		t.Fatalf("save january expense: %v", err)
	}
	if len(entries) != 2 || entries[0].Direction != domain.CashflowDirectionExpense ||
		entries[0].AmountCents != 450_000 || entries[0].Note != "" || entries[0].Version != 1 ||
		entries[1].ItemID != property.ID || entries[1].AmountCents != 100_000 || entries[1].Note != "" {
		t.Fatalf("saved entries = %+v", entries)
	}
	summary, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if !summary.Months[0].Recorded || summary.Months[0].ActualExpenseCents != 550_000 {
		t.Fatalf("january = %+v", summary.Months[0])
	}
	if len(cashflowEntriesFor(summary.Entries, mortgage.ID, "2026-01")) != 1 {
		t.Fatalf("january mortgage entries = %+v", summary.Entries)
	}

	// 只修正其中一个项目：记录版本递增，月合计随之变化。
	entries, err = svc.SaveCashflowExpenseMonth(ctx, owner, "trace", "2026-01", CashflowExpenseMonthInput{Items: []CashflowExpenseMonthItem{
		{ItemID: mortgage.ID, AmountCents: 400_000},
	}})
	if err != nil {
		t.Fatalf("fix mortgage: %v", err)
	}
	if len(entries) != 1 || entries[0].Version != 2 || entries[0].ItemID != mortgage.ID {
		t.Fatalf("fixed entry = %+v", entries)
	}
	summary, err = svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary again: %v", err)
	}
	if summary.Months[0].ActualExpenseCents != 500_000 {
		t.Fatalf("january total = %+v", summary.Months[0])
	}

	// 金额改为 0 按 0 元保留，后续加载与预算更新都不再覆盖手动结果。
	if _, err = svc.SaveCashflowExpenseMonth(ctx, owner, "trace", "2026-01", CashflowExpenseMonthInput{Items: []CashflowExpenseMonthItem{
		{ItemID: mortgage.ID, AmountCents: 0},
	}}); err != nil {
		t.Fatalf("zero mortgage: %v", err)
	}
	if _, err = svc.UpdateCashflowItem(ctx, owner, "trace", mortgage.ID, CashflowItemUpdate{
		CashflowItemInput: CashflowItemInput{
			Year: "2026", Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
			Name: "房贷", AmountCents: 600_000, Frequency: domain.CashflowFrequencyMonthly,
			ExpenseType: domain.CashflowExpenseTypeStable,
		},
		Version: mortgage.Version,
	}); err != nil {
		t.Fatalf("update budget: %v", err)
	}
	summary, err = svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after zero: %v", err)
	}
	janMortgage := cashflowEntriesFor(summary.Entries, mortgage.ID, "2026-01")
	if len(janMortgage) != 1 || janMortgage[0].AmountCents != 0 || janMortgage[0].Note != "" {
		t.Fatalf("zero mortgage entry = %+v", janMortgage)
	}
	if summary.Months[0].ActualExpenseCents != 100_000 {
		t.Fatalf("january after zero = %+v", summary.Months[0])
	}
	// 自动生成的 2 月记录随预算更新为 600,000。
	febMortgage := cashflowEntriesFor(summary.Entries, mortgage.ID, "2026-02")
	if len(febMortgage) != 1 || febMortgage[0].AmountCents != 600_000 || febMortgage[0].Note != cashflowAutoNote {
		t.Fatalf("february auto entry = %+v", febMortgage)
	}

	// 历史上同月同项目的多笔记录（自动 + 手工多笔）在整月保存后合并为一条。
	if _, err = svc.CreateCashflowEntry(ctx, owner, "trace", mortgage.ID, CashflowEntryInput{
		Month: "2026-02", AmountCents: 300_000, Note: "首笔",
	}); err != nil {
		t.Fatalf("legacy first: %v", err)
	}
	if _, err = svc.CreateCashflowEntry(ctx, owner, "trace", mortgage.ID, CashflowEntryInput{
		Month: "2026-02", AmountCents: 200_000, Note: "第二笔",
	}); err != nil {
		t.Fatalf("legacy second: %v", err)
	}
	if _, err = svc.SaveCashflowExpenseMonth(ctx, owner, "trace", "2026-02", CashflowExpenseMonthInput{Items: []CashflowExpenseMonthItem{
		{ItemID: mortgage.ID, AmountCents: 432_100},
	}}); err != nil {
		t.Fatalf("merge february expense: %v", err)
	}
	summary, err = svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after merge: %v", err)
	}
	febMerged := cashflowEntriesFor(summary.Entries, mortgage.ID, "2026-02")
	if len(febMerged) != 1 || febMerged[0].AmountCents != 432_100 || febMerged[0].Note != "" {
		t.Fatalf("merged february entry = %+v", febMerged)
	}

	// 未来月份、非法月份、未知/重复/收入项目、负数金额均拒绝。
	badCases := []struct {
		name  string
		month string
		items []CashflowExpenseMonthItem
	}{
		{"future", "2026-04", []CashflowExpenseMonthItem{{ItemID: mortgage.ID, AmountCents: 100}}},
		{"bad month", "2026-3", []CashflowExpenseMonthItem{{ItemID: mortgage.ID, AmountCents: 100}}},
		{"unknown item", "2026-03", []CashflowExpenseMonthItem{{ItemID: 9999, AmountCents: 100}}},
		{"duplicate item", "2026-03", []CashflowExpenseMonthItem{{ItemID: mortgage.ID, AmountCents: 100}, {ItemID: mortgage.ID, AmountCents: 200}}},
		{"income item", "2026-03", []CashflowExpenseMonthItem{{ItemID: salary.ID, AmountCents: 100}}},
		{"negative", "2026-03", []CashflowExpenseMonthItem{{ItemID: mortgage.ID, AmountCents: -1}}},
		{"empty", "2026-03", nil},
	}
	for _, tc := range badCases {
		if _, err := svc.SaveCashflowExpenseMonth(ctx, owner, "trace", tc.month, CashflowExpenseMonthInput{Items: tc.items}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("%s err = %v", tc.name, err)
		}
	}
}

// cashflowEntriesFor 过滤指定项目与月份的月度记录视图。
func cashflowEntriesFor(entries []CashflowEntryView, itemID uint64, month string) []CashflowEntryView {
	out := make([]CashflowEntryView, 0, 2)
	for _, entry := range entries {
		if entry.ItemID == itemID && entry.Month == month {
			out = append(out, entry)
		}
	}
	return out
}

func TestCashflowAutoGenerateMonthlyRecords(t *testing.T) {
	svc, _ := newService(t)
	fixedCashflowNow(svc, "2026-05-20 12:00")
	ctx, owner := consented(t, svc)

	salary := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Name: "工资", AmountCents: 2_400_000, Frequency: domain.CashflowFrequencyYearly,
	})
	mortgage := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
		Name: "房贷", AmountCents: 600_000, Frequency: domain.CashflowFrequencyQuarterly,
		ExpenseType: domain.CashflowExpenseTypeStable,
	})

	summary, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	// 年度收入 2,400,000 与季度支出 2,400,000 均平摊为每月 200,000，补齐 1~5 月。
	if len(summary.Entries) != 10 {
		t.Fatalf("auto entries = %+v", summary.Entries)
	}
	for _, month := range summary.Months[:5] {
		if !month.Recorded || month.ActualIncomeCents != 200_000 || month.ActualExpenseCents != 200_000 {
			t.Fatalf("month %s = %+v", month.Month, month)
		}
	}
	if summary.Months[5].Recorded || summary.Months[5].ActualIncomeCents != 0 {
		t.Fatalf("未开始的月份不应生成记录: %+v", summary.Months[5])
	}
	for _, entry := range summary.Entries {
		if entry.Note != cashflowAutoNote || entry.AmountCents != 200_000 {
			t.Fatalf("entry = %+v", entry)
		}
	}

	// 重复加载只读标记，不重复生成。
	again, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary again: %v", err)
	}
	if len(again.Entries) != 10 {
		t.Fatalf("duplicated entries = %+v", again.Entries)
	}

	// 将自动生成的 4 月收入改为 0 后按 0 元保留，后续加载不恢复预算金额。
	if _, err := svc.SaveCashflowIncomeMonth(ctx, owner, "trace", "2026-04", CashflowIncomeMonthInput{
		Items: []CashflowIncomeMonthItem{{ItemID: salary.ID, AmountCents: 0}},
	}); err != nil {
		t.Fatalf("zero auto income: %v", err)
	}
	after, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after zero: %v", err)
	}
	if len(after.Entries) != 10 || after.Months[3].ActualIncomeCents != 0 {
		t.Fatalf("after zero = %+v entries %+v", after.Months[3], after.Entries)
	}
	for _, entry := range after.Entries {
		if entry.ItemID == salary.ID && entry.Month == "2026-04" && entry.AmountCents != 0 {
			t.Fatalf("zero auto entry reverted: %+v", entry)
		}
	}
	after, err = svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after zero again: %v", err)
	}
	if len(after.Entries) != 10 {
		t.Fatalf("zero auto entry regenerated = %+v", after.Entries)
	}

	// 删除预算项时自动标记同步清理。
	if err := svc.DeleteCashflowItem(ctx, owner, "trace", mortgage.ID); err != nil {
		t.Fatalf("delete item: %v", err)
	}
	after, err = svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after delete: %v", err)
	}
	if len(after.Entries) != 5 {
		t.Fatalf("entries after item delete = %+v", after.Entries)
	}
}

func TestCashflowAutoGenerateBackfillsPastYear(t *testing.T) {
	svc, _ := newService(t)
	fixedCashflowNow(svc, "2027-02-10 12:00")
	ctx, owner := consented(t, svc)

	createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Year: "2025", Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Name: "2025 工资", AmountCents: 1_200_000, Frequency: domain.CashflowFrequencyYearly,
	})
	summary, err := svc.CashflowSummary(ctx, owner, "2025")
	if err != nil {
		t.Fatalf("summary 2025: %v", err)
	}
	// 往年一次性补齐 12 个月。
	if len(summary.Entries) != 12 {
		t.Fatalf("past year entries = %+v", summary.Entries)
	}
	for _, month := range summary.Months {
		if month.ActualIncomeCents != 100_000 {
			t.Fatalf("month %s = %+v", month.Month, month)
		}
	}
}

func TestCashflowExpenseEntryRecords(t *testing.T) {
	svc, _ := newService(t)
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx, owner := consented(t, svc)

	mortgage := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
		Name: "房贷", AmountCents: 500_000, Frequency: domain.CashflowFrequencyMonthly,
		ExpenseType: domain.CashflowExpenseTypeStable,
	})

	// 支出允许同月多笔，每笔带备注。
	first, err := svc.CreateCashflowEntry(ctx, owner, "trace", mortgage.ID, CashflowEntryInput{
		Month: "2026-03", AmountCents: 100_000, Note: "三月房贷",
	})
	if err != nil {
		t.Fatalf("create first entry: %v", err)
	}
	if first.ItemID != mortgage.ID || first.Direction != domain.CashflowDirectionExpense || first.Note != "三月房贷" {
		t.Fatalf("first = %+v", first)
	}
	if _, err := svc.CreateCashflowEntry(ctx, owner, "trace", mortgage.ID, CashflowEntryInput{
		Month: "2026-03", AmountCents: 50_000,
	}); err != nil {
		t.Fatalf("create second entry: %v", err)
	}
	summary, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	// 3 月已有手工记录不再自动生成；1、2 月由预算自动补齐。
	if summary.Months[2].ActualExpenseCents != 150_000 || len(summary.Entries) != 4 {
		t.Fatalf("march = %+v entries = %+v", summary.Months[2], summary.Entries)
	}

	// 修正金额与备注；旧版本再写触发冲突。
	updated, err := svc.UpdateCashflowEntry(ctx, owner, "trace", first.ID, CashflowEntryInput{
		Month: "2026-03", AmountCents: 120_000, Note: "修正后", Version: first.Version,
	})
	if err != nil {
		t.Fatalf("update entry: %v", err)
	}
	if updated.AmountCents != 120_000 || updated.Note != "修正后" || updated.Version != first.Version+1 {
		t.Fatalf("updated = %+v", updated)
	}
	if _, err := svc.UpdateCashflowEntry(ctx, owner, "trace", first.ID, CashflowEntryInput{
		Month: "2026-03", AmountCents: 1, Version: first.Version,
	}); bizerr.CodeOf(err) != bizerr.CodeConflict {
		t.Fatalf("stale update err = %v", err)
	}

	// 校验：金额、月份、备注、缺失项目。
	badCreate := []CashflowEntryInput{
		{Month: "2026-03", AmountCents: -1},
		{Month: "2026-04", AmountCents: 100},
		{Month: "2026-03", AmountCents: 100, Note: "联系 13800001234"},
	}
	for i, in := range badCreate {
		if _, err := svc.CreateCashflowEntry(ctx, owner, "trace", mortgage.ID, in); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("bad create %d err = %v", i, err)
		}
	}
	if _, err := svc.CreateCashflowEntry(ctx, owner, "trace", 9999, CashflowEntryInput{Month: "2026-03", AmountCents: 100}); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("missing item err = %v", err)
	}
	if _, err := svc.UpdateCashflowEntry(ctx, owner, "trace", 9999, CashflowEntryInput{Month: "2026-03", AmountCents: 100}); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("missing entry update err = %v", err)
	}

	// 删除单条记录后月合计回落。
	second := summary.Entries[len(summary.Entries)-1]
	if err := svc.DeleteCashflowEntry(ctx, owner, "trace", second.ID); err != nil {
		t.Fatalf("delete entry: %v", err)
	}
	summary, err = svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after delete: %v", err)
	}
	if summary.Months[2].ActualExpenseCents != 120_000 || len(summary.Entries) != 3 {
		t.Fatalf("after delete = %+v", summary.Months[2])
	}
	if err := svc.DeleteCashflowEntry(ctx, owner, "trace", 9999); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("delete missing err = %v", err)
	}

	// 删除预算项时级联删除其月度记录。
	if err := svc.DeleteCashflowItem(ctx, owner, "trace", mortgage.ID); err != nil {
		t.Fatalf("delete item: %v", err)
	}
	summary, err = svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after item delete: %v", err)
	}
	if len(summary.Entries) != 0 {
		t.Fatalf("entries after cascade = %+v", summary.Entries)
	}
}

func TestCashflowZeroAmountExpenseEntry(t *testing.T) {
	svc, _ := newService(t)
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx, owner := consented(t, svc)

	mortgage := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
		Name: "房贷", AmountCents: 500_000, Frequency: domain.CashflowFrequencyMonthly,
		ExpenseType: domain.CashflowExpenseTypeStable,
	})

	// 支出记录金额允许为 0（新增与修改）。
	created, err := svc.CreateCashflowEntry(ctx, owner, "trace", mortgage.ID, CashflowEntryInput{
		Month: "2026-03", AmountCents: 0, Note: "零支出",
	})
	if err != nil {
		t.Fatalf("create zero entry: %v", err)
	}
	if created.AmountCents != 0 || created.Note != "零支出" || created.Version != 1 {
		t.Fatalf("zero entry = %+v", created)
	}
	updated, err := svc.UpdateCashflowEntry(ctx, owner, "trace", created.ID, CashflowEntryInput{
		Month: "2026-03", AmountCents: 0, Note: "改为零", Version: created.Version,
	})
	if err != nil {
		t.Fatalf("update zero entry: %v", err)
	}
	if updated.AmountCents != 0 || updated.Note != "改为零" || updated.Version != created.Version+1 {
		t.Fatalf("updated zero entry = %+v", updated)
	}
	// 负数与超出上限仍拒绝。
	if _, err := svc.UpdateCashflowEntry(ctx, owner, "trace", created.ID, CashflowEntryInput{
		Month: "2026-03", AmountCents: -1, Version: updated.Version,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("negative update err = %v", err)
	}
	if _, err := svc.CreateCashflowEntry(ctx, owner, "trace", mortgage.ID, CashflowEntryInput{
		Month: "2026-03", AmountCents: MaxAmountCents + 1,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("over max create err = %v", err)
	}
}

func TestCashflowUpdateAutoEntryClearsAutoNote(t *testing.T) {
	svc, _ := newService(t)
	fixedCashflowNow(svc, "2026-02-10 12:00")
	ctx, owner := consented(t, svc)
	createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
		Name: "房贷", AmountCents: 500_000, Frequency: domain.CashflowFrequencyMonthly,
		ExpenseType: domain.CashflowExpenseTypeStable,
	})
	summary, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	var autoEntry CashflowEntryView
	for _, entry := range summary.Entries {
		if entry.Note == cashflowAutoNote {
			autoEntry = entry
			break
		}
	}
	if autoEntry.ID == 0 {
		t.Fatalf("missing auto entry: %+v", summary.Entries)
	}
	updated, err := svc.UpdateCashflowEntry(ctx, owner, "trace", autoEntry.ID, CashflowEntryInput{
		Month: autoEntry.Month, AmountCents: 450_000, Note: cashflowAutoNote, Version: autoEntry.Version,
	})
	if err != nil {
		t.Fatalf("update auto entry: %v", err)
	}
	if updated.AmountCents != 450_000 || updated.Note != "" || updated.Version != autoEntry.Version+1 {
		t.Fatalf("updated = %+v", updated)
	}
	after, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after update: %v", err)
	}
	found := false
	for _, entry := range after.Entries {
		if entry.ID == autoEntry.ID {
			found = true
			if entry.AmountCents != 450_000 || entry.Note != "" {
				t.Fatalf("entry after update = %+v", entry)
			}
		}
	}
	if !found {
		t.Fatalf("updated entry missing: %+v", after.Entries)
	}
}

func TestCashflowUpdateItemSyncsAutoEntries(t *testing.T) {
	svc, repo := newService(t)
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx, owner := consented(t, svc)

	item := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Year: "2025", Direction: domain.CashflowDirectionExpense, Kind: "custom_expense",
		Name: "提前还贷", AmountCents: 1_200_000, Frequency: domain.CashflowFrequencyYearly,
		ExpenseType: domain.CashflowExpenseTypeFlexible,
	})
	summary, err := svc.CashflowSummary(ctx, owner, "2025")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if len(summary.Entries) != 12 {
		t.Fatalf("auto entries = %+v", summary.Entries)
	}
	var feb CashflowEntryView
	for _, entry := range summary.Entries {
		if entry.ItemID == item.ID && entry.Month == "2025-02" {
			feb = entry
		}
	}
	if feb.ID == 0 || feb.AmountCents != 100_000 || feb.Note != cashflowAutoNote {
		t.Fatalf("feb auto entry = %+v", feb)
	}
	// 手工修改过的记录保留实际值，预算更新不应覆盖。
	if _, err := svc.UpdateCashflowEntry(ctx, owner, "trace", feb.ID, CashflowEntryInput{
		Month: "2025-02", AmountCents: 50_000, Note: "手工调整", Version: feb.Version,
	}); err != nil {
		t.Fatalf("manual feb: %v", err)
	}

	// 年度预算从 12000 元调整为 10000 元（分），未手工修改的自动记录同步新分摊。
	if _, err := svc.UpdateCashflowItem(ctx, owner, "trace", item.ID, CashflowItemUpdate{
		CashflowItemInput: CashflowItemInput{
			Year: "2025", Direction: domain.CashflowDirectionExpense, Kind: "custom_expense",
			Name: "提前还贷", AmountCents: 1_000_000, Frequency: domain.CashflowFrequencyYearly,
			ExpenseType: domain.CashflowExpenseTypeFlexible,
		},
		Version: item.Version,
	}); err != nil {
		t.Fatalf("update item: %v", err)
	}

	after, err := svc.CashflowSummary(ctx, owner, "2025")
	if err != nil {
		t.Fatalf("summary after update: %v", err)
	}
	var autoTotal int64
	for _, entry := range after.Entries {
		if entry.ItemID != item.ID {
			continue
		}
		switch entry.Month {
		case "2025-02":
			if entry.AmountCents != 50_000 || entry.Note != "手工调整" {
				t.Fatalf("manual feb overwritten: %+v", entry)
			}
		case "2025-12":
			if entry.AmountCents != 83_337 || entry.Note != cashflowAutoNote {
				t.Fatalf("dec auto entry = %+v", entry)
			}
			autoTotal += entry.AmountCents
		default:
			if entry.AmountCents != 83_333 || entry.Note != cashflowAutoNote {
				t.Fatalf("auto entry %s = %+v", entry.Month, entry)
			}
			autoTotal += entry.AmountCents
		}
	}
	// 除手工调整的 2 月外，其余 11 个月自动记录合计 = 1,000,000 - 83,333。
	if autoTotal != 916_667 {
		t.Fatalf("auto total = %d", autoTotal)
	}

	// 模拟历史遗留的旧自动记录：读取汇总时应自动校正为当前预算金额。
	rows, err := repo.ListCashflowEntries(ctx, owner, "2025")
	if err != nil {
		t.Fatalf("list rows: %v", err)
	}
	var stale *domain.LedgerCashflowEntry
	for i := range rows {
		if rows[i].ItemID == item.ID && rows[i].Month == "2025-01" {
			stale = &rows[i]
			break
		}
	}
	if stale == nil {
		t.Fatalf("stale jan entry missing")
	}
	dek, keyVersion, err := svc.dekFor(ctx, repo, owner)
	if err != nil {
		t.Fatalf("dek: %v", err)
	}
	expect := stale.Version
	stale.Version = expect + 1
	stale.KeyVersion = keyVersion
	stale.UpdatedAt = svc.nowUTC()
	if err := svc.fillCashflowEntryCiphers(stale, dek, 100_000, cashflowAutoNote); err != nil {
		t.Fatalf("forge stale entry: %v", err)
	}
	stale.RowMAC = svc.keys.RowMAC(svc.cashflowEntryRow(stale).Canonical())
	ok, err := repo.UpdateCashflowEntry(ctx, stale, expect)
	if err != nil || !ok {
		t.Fatalf("write stale entry: ok=%v err=%v", ok, err)
	}
	repaired, err := svc.CashflowSummary(ctx, owner, "2025")
	if err != nil {
		t.Fatalf("summary repair: %v", err)
	}
	repairedJan := false
	for _, entry := range repaired.Entries {
		if entry.ItemID == item.ID && entry.Month == "2025-01" {
			repairedJan = true
			if entry.AmountCents != 83_333 || entry.Note != cashflowAutoNote {
				t.Fatalf("stale entry not repaired: %+v", entry)
			}
		}
	}
	if !repairedJan {
		t.Fatalf("repaired jan entry missing")
	}
}

func TestCashflowUpdateDeleteAndReorder(t *testing.T) {
	svc, _ := newService(t)
	svc.opts.MaxItems = 200
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx, owner := consented(t, svc)

	first := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Name: "工资", AmountCents: 2_400_000, Frequency: domain.CashflowFrequencyYearly,
	})
	second := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
		Name: "房贷", AmountCents: 500_000, Frequency: domain.CashflowFrequencyMonthly,
		ExpenseType: domain.CashflowExpenseTypeStable,
	})

	updated, err := svc.UpdateCashflowItem(ctx, owner, "trace", second.ID, CashflowItemUpdate{
		CashflowItemInput: CashflowItemInput{
			Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
			Name: "房贷（新）", AmountCents: 600_000, Frequency: domain.CashflowFrequencyMonthly,
			ExpenseType: domain.CashflowExpenseTypeStable,
		},
		Version: second.Version,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Name != "房贷（新）" || updated.AnnualCents != 7_200_000 || updated.Version != second.Version+1 {
		t.Fatalf("updated = %+v", updated)
	}

	// 版本冲突。
	if _, err := svc.UpdateCashflowItem(ctx, owner, "trace", second.ID, CashflowItemUpdate{
		CashflowItemInput: CashflowItemInput{
			Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
			Name: "x", AmountCents: 1, Frequency: domain.CashflowFrequencyMonthly,
			ExpenseType: domain.CashflowExpenseTypeStable,
		},
		Version: second.Version,
	}); bizerr.CodeOf(err) != bizerr.CodeConflict {
		t.Fatalf("stale update err = %v", err)
	}

	// 排序：把支出项排到前面。
	if err := svc.ReorderCashflowItems(ctx, owner, "trace", []uint64{second.ID, first.ID}); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	summary, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if summary.Items[0].ID != second.ID || summary.Items[0].SortOrder != 0 {
		t.Fatalf("reorder result = %+v", summary.Items)
	}

	// 删除预算项后不再出现在汇总中。
	if err := svc.DeleteCashflowItem(ctx, owner, "trace", first.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	summary, err = svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after delete: %v", err)
	}
	if len(summary.Items) != 1 || summary.Planned.IncomeCents != 0 {
		t.Fatalf("summary after delete = %+v", summary)
	}
}

func TestCashflowBudgetIsolatedByYear(t *testing.T) {
	svc, repo := newService(t)
	svc.opts.MaxItems = 200
	fixedCashflowNow(svc, "2027-02-10 12:00")
	ctx, owner := consented(t, svc)

	older := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Year: "2026", Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Name: "2026 工资", AmountCents: 2_400_000, Frequency: domain.CashflowFrequencyYearly,
	})
	newer := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Year: "2027", Direction: domain.CashflowDirectionExpense, Kind: domain.CashflowKindMortgage,
		Name: "2027 房贷", AmountCents: 500_000, Frequency: domain.CashflowFrequencyMonthly,
		ExpenseType: domain.CashflowExpenseTypeStable,
	})
	// 排序号按年度各自从 0 开始。
	if older.SortOrder != 0 || newer.SortOrder != 0 || older.Year != "2026" || newer.Year != "2027" {
		t.Fatalf("items = %+v / %+v", older, newer)
	}

	sum2026, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary 2026: %v", err)
	}
	if len(sum2026.Items) != 1 || sum2026.Items[0].ID != older.ID || sum2026.Planned.IncomeCents != 2_400_000 {
		t.Fatalf("2026 summary = %+v", sum2026)
	}
	sum2027, err := svc.CashflowSummary(ctx, owner, "2027")
	if err != nil {
		t.Fatalf("summary 2027: %v", err)
	}
	if len(sum2027.Items) != 1 || sum2027.Items[0].ID != newer.ID || sum2027.Planned.ExpenseCents != 6_000_000 {
		t.Fatalf("2027 summary = %+v", sum2027)
	}

	// 非法年度拒绝。
	if _, err := svc.CreateCashflowItem(ctx, owner, "trace", CashflowItemInput{
		Year: "1999", Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Name: "越界", AmountCents: 100, Frequency: domain.CashflowFrequencyMonthly,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("invalid year err = %v", err)
	}

	// 收入记录必须落在预算所属年度。
	if _, err := svc.SaveCashflowIncomeMonth(ctx, owner, "trace", "2027-01", CashflowIncomeMonthInput{
		Items: []CashflowIncomeMonthItem{{ItemID: older.ID, AmountCents: 100}},
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("cross-year income err = %v", err)
	}

	// 支出记录不能跨预算年度。
	if _, err := svc.CreateCashflowEntry(ctx, owner, "trace", newer.ID, CashflowEntryInput{
		Month: "2026-12", AmountCents: 100,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("cross-year expense err = %v", err)
	}
	entry, err := svc.CreateCashflowEntry(ctx, owner, "trace", newer.ID, CashflowEntryInput{
		Month: "2027-01", AmountCents: 100,
	})
	if err != nil {
		t.Fatalf("create 2027 entry: %v", err)
	}
	if _, err := svc.UpdateCashflowEntry(ctx, owner, "trace", entry.ID, CashflowEntryInput{
		Month: "2026-12", AmountCents: 200, Version: entry.Version,
	}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("cross-year entry update err = %v", err)
	}

	// 历史预算项回填年度并重算 MAC。
	now := time.Date(2027, 2, 10, 12, 0, 0, 0, time.UTC)
	dek, _, err := svc.dekFor(ctx, repo, owner)
	if err != nil {
		t.Fatalf("dek: %v", err)
	}
	legacy := &domain.LedgerCashflowItem{
		OwnerRef: owner, RowUID: "legacy-row", Year: "",
		Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Frequency: domain.CashflowFrequencyMonthly, KeyVersion: 1, Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := svc.fillCashflowItemCiphers(legacy, dek, CashflowItemInput{Name: "历史工资", AmountCents: 100_000}); err != nil {
		t.Fatalf("fill legacy ciphers: %v", err)
	}
	legacy.RowMAC = svc.keys.RowMAC(svc.cashflowItemRow(legacy).Canonical())
	if err := repo.CreateCashflowItem(ctx, legacy); err != nil {
		t.Fatalf("create legacy: %v", err)
	}
	n, err := svc.BackfillCashflowItemYears(ctx, "2026")
	if err != nil || n != 1 {
		t.Fatalf("backfill = %d, %v", n, err)
	}
	rows, err := repo.ListCashflowItemsByYear(ctx, owner, "2026")
	if err != nil || len(rows) != 2 {
		t.Fatalf("2026 items after backfill = %+v, %v", rows, err)
	}
	// 回填后必须能通过行 MAC 校验：回填若顺带改写 updated_at，读取会报完整性校验失败。
	sumAfter, err := svc.CashflowSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after backfill: %v", err)
	}
	if len(sumAfter.Items) != 2 || sumAfter.Planned.IncomeCents != 3_600_000 {
		t.Fatalf("2026 summary after backfill = %+v", sumAfter)
	}
}
