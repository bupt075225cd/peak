package domain

import "testing"

func TestLedgerIncomeCategories(t *testing.T) {
	categories := LedgerIncomeCategories()
	if len(categories) != 2 {
		t.Fatalf("categories = %d, want 2", len(categories))
	}
	if categories[0].Key != LedgerIncomeCategoryFixedExpense || categories[0].Direction != LedgerIncomeDirectionExpense {
		t.Fatalf("expense category = %+v", categories[0])
	}
	if categories[1].Key != LedgerIncomeCategoryFixedIncome || categories[1].Direction != LedgerIncomeDirectionIncome {
		t.Fatalf("income category = %+v", categories[1])
	}
	for _, want := range []string{"物业费", "通信费", "电费", "停车费", "燃气费", "水费", "房贷", "保险", "学费", "学杂费", "房租"} {
		found := false
		for _, sub := range categories[0].SubTypes {
			if sub.Label == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing expense subtype %q", want)
		}
	}
	foundFund := false
	for _, sub := range categories[1].SubTypes {
		if sub.Key == "housing_fund" && sub.Label == "公积金" {
			foundFund = true
		}
	}
	if !foundFund {
		t.Fatal("missing housing_fund income subtype")
	}
}

func TestLedgerIncomeHelpers(t *testing.T) {
	if LedgerIncomeCategoryLabel(LedgerIncomeCategoryFixedExpense) != "固定支出" {
		t.Fatal("category label mismatch")
	}
	if LedgerIncomeCategoryLabel("unknown") != "unknown" {
		t.Fatal("unknown category should return key")
	}
	if LedgerIncomeSubTypeLabel("mortgage") != "房贷" || LedgerIncomeSubTypeLabel("unknown") != "unknown" {
		t.Fatal("subtype label mismatch")
	}
	if !LedgerIncomeSubTypeBelongsTo(LedgerIncomeCategoryFixedExpense, "mortgage") {
		t.Fatal("mortgage should belong to fixed expense")
	}
	if LedgerIncomeSubTypeBelongsTo(LedgerIncomeCategoryFixedIncome, "mortgage") {
		t.Fatal("mortgage should not belong to fixed income")
	}
	if LedgerIncomeDirectionForCategory(LedgerIncomeCategoryFixedIncome) != LedgerIncomeDirectionIncome {
		t.Fatal("income direction mismatch")
	}
	if LedgerIncomeDirectionForCategory("unknown") != "" {
		t.Fatal("unknown category direction should be empty")
	}
	if !LedgerIncomeSubTypeIsPassive(LedgerIncomeCategoryFixedIncome, "interest") {
		t.Fatal("interest should be passive")
	}
	if LedgerIncomeSubTypeIsPassive(LedgerIncomeCategoryFixedIncome, "salary") {
		t.Fatal("salary should not be passive")
	}
	if LedgerIncomeSubTypeIsPassive(LedgerIncomeCategoryFixedIncome, "unknown") {
		t.Fatal("unknown subtype should not be passive")
	}
}

func TestLedgerIncomeYear(t *testing.T) {
	cases := map[string]string{
		"2026-03-01": "2026",
		"2026/03/01": "",
		"2026-3-1":   "",
		"bad":        "",
	}
	for date, want := range cases {
		if got := LedgerIncomeYear(date); got != want {
			t.Fatalf("LedgerIncomeYear(%q) = %q, want %q", date, got, want)
		}
	}
}
