package domain

import "testing"

func TestCashflowMetaShape(t *testing.T) {
	meta := LedgerCashflowMeta()
	if len(meta.Frequencies) != 3 || len(meta.IncomeKinds) != 5 || len(meta.ExpenseKinds) != 11 ||
		len(meta.ExpenseTypes) != 3 {
		t.Fatalf("meta = %d/%d/%d/%d", len(meta.Frequencies), len(meta.IncomeKinds), len(meta.ExpenseKinds), len(meta.ExpenseTypes))
	}
	for _, kind := range append(append([]CashflowKindMeta{}, meta.IncomeKinds...), meta.ExpenseKinds...) {
		if kind.Label == "" || kind.Icon == "" || CashflowFrequencyMonths(kind.DefaultFrequency) == 0 {
			t.Fatalf("kind metadata incomplete: %+v", kind)
		}
	}
	for _, kind := range meta.ExpenseKinds {
		if kind.DefaultExpenseType != CashflowExpenseTypeStable && kind.DefaultExpenseType != CashflowExpenseTypeFlexible {
			t.Fatalf("expense default type = %+v", kind)
		}
	}
	for _, kind := range meta.IncomeKinds {
		if kind.DefaultExpenseType != "" {
			t.Fatalf("income kind should not carry expense type: %+v", kind)
		}
	}
	if !CashflowKindMetaByKey(CashflowDirectionIncome, CashflowKindRentIncome).DefaultPassive {
		t.Fatal("rent income should default to passive")
	}
	if !CashflowKindMetaByKey(CashflowDirectionIncome, CashflowKindCustomIncome).AllowsPassive {
		t.Fatal("custom income should allow passive")
	}
}

func TestCashflowKindLookups(t *testing.T) {
	if got := CashflowKindMetaByKey(CashflowDirectionIncome, CashflowKindSalary); got == nil || got.Label != "工资酬劳" {
		t.Fatalf("income lookup = %+v", got)
	}
	if got := CashflowKindMetaByKey(CashflowDirectionExpense, CashflowKindMortgage); got == nil || got.Label != "房贷" {
		t.Fatalf("expense lookup = %+v", got)
	}
	if got := CashflowKindMetaByKey(CashflowDirectionIncome, CashflowKindMortgage); got != nil {
		t.Fatalf("cross-direction lookup = %+v", got)
	}
	if got := CashflowKindMetaByKey("unknown", CashflowKindSalary); got == nil {
		t.Fatal("unknown direction should fall back to income list")
	}
	if got := CashflowKindLabel(CashflowKindWater); got != "水费" {
		t.Fatalf("label = %q", got)
	}
	if got := CashflowKindLabel("mystery"); got != "mystery" {
		t.Fatalf("unknown label = %q", got)
	}
}

func TestCashflowFrequencyMath(t *testing.T) {
	cases := map[string]int{
		CashflowFrequencyYearly:    1,
		CashflowFrequencyQuarterly: 4,
		CashflowFrequencyMonthly:   12,
		"weekly":                   0,
	}
	for frequency, want := range cases {
		if got := CashflowFrequencyMonths(frequency); got != want {
			t.Fatalf("months(%s) = %d, want %d", frequency, got, want)
		}
	}
	if got := CashflowAnnualCents(100, CashflowFrequencyMonthly); got != 1200 {
		t.Fatalf("annual monthly = %d", got)
	}
	if got := CashflowAnnualCents(100, CashflowFrequencyQuarterly); got != 400 {
		t.Fatalf("annual quarterly = %d", got)
	}
	if got := CashflowAnnualCents(100, "weekly"); got != 0 {
		t.Fatalf("annual unknown = %d", got)
	}
}

func TestMigrateDropsLegacyCashflowMonthsTable(t *testing.T) {
	db := openTestDB(t)
	if err := db.Exec("CREATE TABLE ledger_cashflow_months (id integer primary key)").Error; err != nil {
		t.Fatalf("create legacy table: %v", err)
	}
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if db.Migrator().HasTable("ledger_cashflow_months") {
		t.Fatal("legacy ledger_cashflow_months should be dropped")
	}
	// 旧表不存在时再次迁移应保持幂等。
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate again: %v", err)
	}
}
