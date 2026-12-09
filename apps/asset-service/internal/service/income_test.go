package service

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"

	"peak/libs/domain"
	bizerr "peak/libs/errors"
)

func createIncome(t *testing.T, svc *Service, ctx context.Context, owner, date, category, sub string, cents int64) *IncomeEntryView {
	t.Helper()
	view, err := svc.CreateIncomeEntry(ctx, owner, "trace", IncomeEntryInput{
		OccurDate: date, Category: category, SubType: sub, AmountCents: cents,
	})
	if err != nil {
		t.Fatalf("create income %s/%s: %v", category, sub, err)
	}
	return view
}

func TestIncomeSummaryMetrics(t *testing.T) {
	svc, _ := newService(t)
	svc.opts.MaxItems = 100
	ctx, owner := consented(t, svc)

	createIncome(t, svc, ctx, owner, "2026-01-05", domain.LedgerIncomeCategoryFixedIncome, "salary", 1_000_000)
	createIncome(t, svc, ctx, owner, "2026-01-10", domain.LedgerIncomeCategoryFixedIncome, "housing_fund", 200_000)
	createIncome(t, svc, ctx, owner, "2026-02-01", domain.LedgerIncomeCategoryFixedIncome, "interest", 50_000)
	createIncome(t, svc, ctx, owner, "2026-01-20", domain.LedgerIncomeCategoryFixedExpense, "mortgage", 300_000)
	createIncome(t, svc, ctx, owner, "2026-02-05", domain.LedgerIncomeCategoryFixedExpense, "property_fee", 50_000)

	summary, err := svc.IncomeSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if summary.TotalIncomeCents != 1_250_000 || summary.TotalExpenseCents != 350_000 ||
		summary.FixedExpenseCents != 350_000 || summary.PassiveIncomeCents != 50_000 ||
		summary.BalanceCents != 900_000 || summary.EntryCount != 5 {
		t.Fatalf("summary totals = %+v", summary)
	}
	assertRatio(t, summary.FixedExpenseRatio, 350_000.0/1_250_000)
	assertRatio(t, summary.SurplusRatio, 900_000.0/1_250_000)
	assertRatio(t, summary.FinancialFreedom, 50_000.0/350_000)
	if len(summary.Breakdown) != 5 {
		t.Fatalf("breakdown len = %d, want 5", len(summary.Breakdown))
	}
	if len(summary.Entries) != 5 || summary.Entries[0].OccurDate != "2026-01-05" {
		t.Fatalf("entries not sorted by date: %+v", summary.Entries)
	}

	// 其他年度互不影响。
	other, err := svc.IncomeSummary(ctx, owner, "2025")
	if err != nil {
		t.Fatalf("empty year: %v", err)
	}
	if other.EntryCount != 0 || other.FixedExpenseRatio != nil || other.SurplusRatio != nil || other.FinancialFreedom != nil {
		t.Fatalf("empty year summary = %+v", other)
	}
}

func assertRatio(t *testing.T, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 1e-9 {
		t.Fatalf("ratio = %v, want %v", got, want)
	}
}

func TestIncomeUpdateAndDelete(t *testing.T) {
	svc, repo := newService(t)
	ctx, owner := consented(t, svc)

	view := createIncome(t, svc, ctx, owner, "2026-03-01", domain.LedgerIncomeCategoryFixedExpense, "rent", 500_000)

	_, err := svc.UpdateIncomeEntry(ctx, owner, "trace", view.ID, IncomeEntryUpdate{
		IncomeEntryInput: IncomeEntryInput{
			OccurDate: "2026-03-01", Category: domain.LedgerIncomeCategoryFixedExpense,
			SubType: "rent", AmountCents: 600_000,
		},
		Version: view.Version + 1,
	})
	if bizerr.CodeOf(err) != bizerr.CodeConflict {
		t.Fatalf("stale update err = %v, want conflict", err)
	}

	updated, err := svc.UpdateIncomeEntry(ctx, owner, "trace", view.ID, IncomeEntryUpdate{
		IncomeEntryInput: IncomeEntryInput{
			OccurDate: "2026-04-01", Category: domain.LedgerIncomeCategoryFixedExpense,
			SubType: "mortgage", AmountCents: 600_000, Note: "调整",
		},
		Version: view.Version,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Version != view.Version+1 || updated.AmountCents != 600_000 || updated.OccurDate != "2026-04-01" {
		t.Fatalf("updated = %+v", updated)
	}

	summary, err := svc.IncomeSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after update: %v", err)
	}
	if summary.EntryCount != 1 || summary.FixedExpenseCents != 600_000 || summary.Entries[0].SubType != "mortgage" {
		t.Fatalf("summary after update = %+v", summary)
	}

	if err := svc.DeleteIncomeEntry(ctx, owner, "trace", view.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := svc.DeleteIncomeEntry(ctx, owner, "trace", view.ID); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("delete missing err = %v, want not found", err)
	}
	summary, err = svc.IncomeSummary(ctx, owner, "2026")
	if err != nil {
		t.Fatalf("summary after delete: %v", err)
	}
	if summary.EntryCount != 0 {
		t.Fatalf("entry count after delete = %d", summary.EntryCount)
	}

	// 未同意时禁止写入。
	if _, err := svc.CreateIncomeEntry(ctx, svc.OwnerRef(9), "trace", IncomeEntryInput{
		OccurDate: "2026-01-01", Category: domain.LedgerIncomeCategoryFixedIncome, SubType: "salary", AmountCents: 100,
	}); bizerr.CodeOf(err) != bizerr.CodeForbidden {
		t.Fatalf("create without consent err = %v, want forbidden", err)
	}
	_ = repo
}

func TestIncomeValidation(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)

	cases := []IncomeEntryInput{
		{OccurDate: "2026/01/01", Category: domain.LedgerIncomeCategoryFixedExpense, SubType: "rent", AmountCents: 100},
		{OccurDate: "1999-01-01", Category: domain.LedgerIncomeCategoryFixedExpense, SubType: "rent", AmountCents: 100},
		{OccurDate: "2026-01-01", Category: "unknown", SubType: "rent", AmountCents: 100},
		{OccurDate: "2026-01-01", Category: domain.LedgerIncomeCategoryFixedExpense, Direction: domain.LedgerIncomeDirectionIncome, SubType: "rent", AmountCents: 100},
		{OccurDate: "2026-01-01", Category: domain.LedgerIncomeCategoryFixedExpense, SubType: "salary", AmountCents: 100},
		{OccurDate: "2026-01-01", Category: domain.LedgerIncomeCategoryFixedExpense, SubType: "", AmountCents: 100},
		{OccurDate: "2026-01-01", Category: domain.LedgerIncomeCategoryFixedExpense, SubType: "rent", AmountCents: 0},
		{OccurDate: "2026-01-01", Category: domain.LedgerIncomeCategoryFixedExpense, SubType: "rent", AmountCents: MaxAmountCents + 1},
		{OccurDate: "2026-01-01", Category: domain.LedgerIncomeCategoryFixedExpense, SubType: "rent", AmountCents: 100, Note: "联系 13800001234"},
	}
	for i, in := range cases {
		if _, err := svc.CreateIncomeEntry(ctx, owner, "trace", in); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("case %d err = %v, want invalid argument", i, err)
		}
	}

	// 方向缺省时按大类补全。
	view := createIncome(t, svc, ctx, owner, "2026-05-01", domain.LedgerIncomeCategoryFixedIncome, "salary", 100)
	if view.Direction != domain.LedgerIncomeDirectionIncome {
		t.Fatalf("direction = %q, want income", view.Direction)
	}
}

func TestIncomeSummaryDefaultsYearAndDetectsTamper(t *testing.T) {
	svc, repo := newService(t)
	ctx, owner := consented(t, svc)
	now := time.Now().Format("2006-01-02")
	view := createIncome(t, svc, ctx, owner, now, domain.LedgerIncomeCategoryFixedIncome, "salary", 100)

	summary, err := svc.IncomeSummary(ctx, owner, "")
	if err != nil {
		t.Fatalf("summary default year: %v", err)
	}
	if summary.Year != time.Now().Format("2006") || summary.EntryCount != 1 {
		t.Fatalf("default year summary = %+v", summary)
	}
	if normalizeIncomeYear("abcd", time.Now()) != time.Now().Format("2006") {
		t.Fatal("invalid year should fall back to current year")
	}

	row, err := repo.GetIncomeEntry(ctx, owner, view.ID)
	if err != nil || row == nil {
		t.Fatalf("get row: %v", err)
	}
	row.AmtCipher[0] ^= 0xff
	if ok, err := repo.UpdateIncomeEntry(ctx, row, row.Version); err != nil || !ok {
		t.Fatalf("tamper update = %v, %v", ok, err)
	}
	if _, err := svc.IncomeSummary(ctx, owner, time.Now().Format("2006")); bizerr.CodeOf(err) != bizerr.CodeInternal {
		t.Fatalf("tampered summary err = %v, want internal", err)
	}
}

func TestIncomeExportIncludesEntries(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	createIncome(t, svc, ctx, owner, "2026-06-01", domain.LedgerIncomeCategoryFixedIncome, "salary", 100)

	raw, _, err := svc.Export(ctx, owner, "trace")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	var payload struct {
		IncomeEntries []IncomeEntryView `json:"income_entries"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if len(payload.IncomeEntries) != 1 || payload.IncomeEntries[0].SubType != "salary" {
		t.Fatalf("export income entries = %+v", payload.IncomeEntries)
	}
}
