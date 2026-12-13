package repository

import (
	"context"
	"testing"
	"time"

	"peak/libs/domain"
)

func sampleCashflowItem(owner string) *domain.LedgerCashflowItem {
	now := time.Now().UTC().Truncate(time.Second)
	return &domain.LedgerCashflowItem{
		OwnerRef: owner, RowUID: "row-" + owner, Year: "2026",
		Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Frequency: domain.CashflowFrequencyMonthly, KeyVersion: 1, Version: 1,
		NameCipher: []byte("n"), AmountCipher: []byte("a"), RowMAC: []byte("mac"),
		CreatedAt: now, UpdatedAt: now,
	}
}

func TestCashflowItemRepository(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	first := sampleCashflowItem("owner-flow")
	first.SortOrder = 1
	if err := r.CreateCashflowItem(ctx, first); err != nil {
		t.Fatalf("create first: %v", err)
	}
	second := sampleCashflowItem("owner-flow")
	second.RowUID = "row-second"
	second.Direction = domain.CashflowDirectionExpense
	second.Kind = domain.CashflowKindMortgage
	second.ExpenseType = domain.CashflowExpenseTypeStable
	second.SortOrder = 0
	if err := r.CreateCashflowItem(ctx, second); err != nil {
		t.Fatalf("create second: %v", err)
	}
	// 其他用户的项不应出现。
	if err := r.CreateCashflowItem(ctx, sampleCashflowItem("other")); err != nil {
		t.Fatalf("create other: %v", err)
	}

	if n, err := r.CountCashflowItems(ctx, "owner-flow"); err != nil || n != 2 {
		t.Fatalf("count = %d, %v", n, err)
	}
	rows, err := r.ListCashflowItems(ctx, "owner-flow")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(rows) != 2 || rows[0].ID != second.ID || rows[1].ID != first.ID {
		t.Fatalf("list order = %+v", rows)
	}

	got, err := r.GetCashflowItem(ctx, "owner-flow", first.ID)
	if err != nil || got == nil || got.NameCipher[0] != 'n' {
		t.Fatalf("get = %+v, %v", got, err)
	}
	if got, _ = r.GetCashflowItem(ctx, "other", first.ID); got != nil {
		t.Fatal("cross-owner get should be nil")
	}

	// 版本条件更新。
	first.Version = 2
	first.SortOrder = 5
	first.RowMAC = []byte("mac2")
	ok, err := r.UpdateCashflowItem(ctx, first, 1)
	if err != nil || !ok {
		t.Fatalf("update = %v, %v", ok, err)
	}
	if ok, _ = r.UpdateCashflowItem(ctx, first, 1); ok {
		t.Fatal("stale update should not affect rows")
	}
	got, _ = r.GetCashflowItem(ctx, "owner-flow", first.ID)
	if got == nil || got.Version != 2 || got.SortOrder != 5 {
		t.Fatalf("after update = %+v", got)
	}

	// 排序写入（含 MAC）。
	second.SortOrder = 0
	second.RowMAC = []byte("mac-reordered")
	if err := r.ReorderCashflowItems(ctx, "owner-flow", []domain.LedgerCashflowItem{*second, *first}); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	rows, _ = r.ListCashflowItems(ctx, "owner-flow")
	if rows[0].ID != second.ID || string(rows[0].RowMAC) != "mac-reordered" {
		t.Fatalf("reordered rows = %+v", rows)
	}

	if err := r.DeleteCashflowItem(ctx, "owner-flow", first.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got, _ = r.GetCashflowItem(ctx, "owner-flow", first.ID); got != nil {
		t.Fatal("deleted item should be gone")
	}
	if n, _ := r.CountCashflowItems(ctx, "owner-flow"); n != 1 {
		t.Fatalf("count after delete = %d", n)
	}
}

func sampleCashflowEntry(owner, month string, itemID uint64, direction string) *domain.LedgerCashflowEntry {
	now := time.Now().UTC().Truncate(time.Second)
	return &domain.LedgerCashflowEntry{
		OwnerRef: owner, RowUID: "row-" + month + direction, ItemID: itemID,
		Month: month, Direction: direction,
		KeyVersion: 1, Version: 1, AmountCipher: []byte("a"), NoteCipher: []byte("t"),
		RowMAC: []byte("mac"), CreatedAt: now, UpdatedAt: now,
	}
}

func TestCashflowEntryRepository(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	income := sampleCashflowEntry("owner-entry", "2026-01", 7, domain.CashflowDirectionIncome)
	if err := r.CreateCashflowEntry(ctx, income); err != nil {
		t.Fatalf("create income: %v", err)
	}
	expense := sampleCashflowEntry("owner-entry", "2026-01", 8, domain.CashflowDirectionExpense)
	expense.RowUID = "row-expense"
	if err := r.CreateCashflowEntry(ctx, expense); err != nil {
		t.Fatalf("create expense: %v", err)
	}
	if err := r.CreateCashflowEntry(ctx, sampleCashflowEntry("owner-entry", "2025-12", 7, domain.CashflowDirectionIncome)); err != nil {
		t.Fatalf("create previous year: %v", err)
	}
	// 其他用户的记录不应出现。
	if err := r.CreateCashflowEntry(ctx, sampleCashflowEntry("other", "2026-01", 7, domain.CashflowDirectionIncome)); err != nil {
		t.Fatalf("create other owner: %v", err)
	}

	rows, err := r.ListCashflowEntries(ctx, "owner-entry", "2026")
	if err != nil || len(rows) != 2 {
		t.Fatalf("list year = %d, %v", len(rows), err)
	}
	all, err := r.ListAllCashflowEntries(ctx, "owner-entry")
	if err != nil || len(all) != 3 {
		t.Fatalf("list all = %d, %v", len(all), err)
	}

	got, err := r.GetCashflowEntry(ctx, "owner-entry", income.ID)
	if err != nil || got == nil || got.ItemID != 7 {
		t.Fatalf("get = %+v, %v", got, err)
	}
	if got, _ = r.GetCashflowEntry(ctx, "other", income.ID); got != nil {
		t.Fatal("cross-owner get should be nil")
	}
	if got, _ = r.GetCashflowEntryByItemMonth(ctx, "owner-entry", 7, "2026-01"); got == nil || got.ID != income.ID {
		t.Fatalf("by item month = %+v", got)
	}
	if got, _ = r.GetCashflowEntryByItemMonth(ctx, "owner-entry", 8, "2026-02"); got != nil {
		t.Fatal("missing item month should be nil")
	}

	income.Version = 2
	income.RowMAC = []byte("mac2")
	ok, err := r.UpdateCashflowEntry(ctx, income, 1)
	if err != nil || !ok {
		t.Fatalf("update = %v, %v", ok, err)
	}
	if ok, _ = r.UpdateCashflowEntry(ctx, income, 1); ok {
		t.Fatal("stale entry update should not affect rows")
	}
	got, _ = r.GetCashflowEntry(ctx, "owner-entry", income.ID)
	if got == nil || got.Version != 2 || string(got.RowMAC) != "mac2" {
		t.Fatalf("after update = %+v", got)
	}

	if err := r.DeleteCashflowEntry(ctx, "owner-entry", expense.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got, _ = r.GetCashflowEntry(ctx, "owner-entry", expense.ID); got != nil {
		t.Fatal("deleted entry should be gone")
	}

	// 删除预算项时清理其全部月度记录。
	if err := r.DeleteCashflowEntriesByItem(ctx, "owner-entry", 7); err != nil {
		t.Fatalf("delete by item: %v", err)
	}
	all, _ = r.ListAllCashflowEntries(ctx, "owner-entry")
	if len(all) != 0 {
		t.Fatalf("entries after cascade = %+v", all)
	}
}

func TestCashflowAutoRecordRepository(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()

	mustCreate := func(owner string, itemID uint64, month string) {
		t.Helper()
		if err := r.CreateCashflowAutoRecord(ctx, &domain.LedgerCashflowAutoRecord{
			OwnerRef: owner, ItemID: itemID, Month: month, CreatedAt: now,
		}); err != nil {
			t.Fatalf("create auto record: %v", err)
		}
	}
	mustCreate("owner-auto", 1, "2026-01")
	// 唯一索引冲突时忽略，保持幂等。
	mustCreate("owner-auto", 1, "2026-01")
	mustCreate("owner-auto", 1, "2026-02")
	mustCreate("owner-auto", 2, "2026-01")
	mustCreate("other-auto", 1, "2026-01")

	rows, err := r.ListCashflowAutoRecords(ctx, "owner-auto", "2026")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(rows) != 3 || rows[0].ItemID != 1 || rows[0].Month != "2026-01" || rows[2].ItemID != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	if rows, _ = r.ListCashflowAutoRecords(ctx, "owner-auto", "2025"); len(rows) != 0 {
		t.Fatalf("cross-year rows = %+v", rows)
	}

	if err := r.DeleteCashflowAutoRecordsByItem(ctx, "owner-auto", 1); err != nil {
		t.Fatalf("delete by item: %v", err)
	}
	rows, _ = r.ListCashflowAutoRecords(ctx, "owner-auto", "2026")
	if len(rows) != 1 || rows[0].ItemID != 2 {
		t.Fatalf("after delete = %+v", rows)
	}
	if rows, _ = r.ListCashflowAutoRecords(ctx, "other-auto", "2026"); len(rows) != 1 {
		t.Fatalf("other owner = %+v", rows)
	}
}

func TestCashflowItemYearScope(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	first := sampleCashflowItem("owner-year")
	first.RowUID = "row-year-1"
	second := sampleCashflowItem("owner-year")
	second.RowUID = "row-year-2"
	second.Year = "2027"
	if err := r.CreateCashflowItem(ctx, first); err != nil {
		t.Fatalf("create first: %v", err)
	}
	if err := r.CreateCashflowItem(ctx, second); err != nil {
		t.Fatalf("create second: %v", err)
	}

	if n, err := r.CountCashflowItemsByYear(ctx, "owner-year", "2026"); err != nil || n != 1 {
		t.Fatalf("count 2026 = %d, %v", n, err)
	}
	if n, err := r.CountCashflowItemsByYear(ctx, "owner-year", "2027"); err != nil || n != 1 {
		t.Fatalf("count 2027 = %d, %v", n, err)
	}
	rows, err := r.ListCashflowItemsByYear(ctx, "owner-year", "2027")
	if err != nil || len(rows) != 1 || rows[0].ID != second.ID {
		t.Fatalf("list 2027 = %+v, %v", rows, err)
	}
	if rows, _ := r.ListCashflowItemsByYear(ctx, "owner-year", "2025"); len(rows) != 0 {
		t.Fatalf("list 2025 = %+v", rows)
	}

	// 历史行（无年度）可被启动迁移检索、回填并重算 MAC。
	legacy := sampleCashflowItem("owner-year")
	legacy.RowUID = "row-year-legacy"
	legacy.Year = ""
	legacy.RowMAC = []byte("legacy-mac")
	if err := r.CreateCashflowItem(ctx, legacy); err != nil {
		t.Fatalf("create legacy: %v", err)
	}
	pending, err := r.ListCashflowItemsWithoutYear(ctx)
	if err != nil || len(pending) != 1 || pending[0].ID != legacy.ID {
		t.Fatalf("pending legacy = %+v, %v", pending, err)
	}
	legacy.Year = "2026"
	legacy.RowMAC = []byte("new-mac")
	updated, err := r.UpdateCashflowItemYear(ctx, legacy)
	if err != nil || !updated {
		t.Fatalf("backfill year = %v, %v", updated, err)
	}
	if pending, _ = r.ListCashflowItemsWithoutYear(ctx); len(pending) != 0 {
		t.Fatalf("pending after backfill = %+v", pending)
	}
	got, _ := r.GetCashflowItem(ctx, "owner-year", legacy.ID)
	if got == nil || got.Year != "2026" || string(got.RowMAC) != "new-mac" {
		t.Fatalf("backfilled item = %+v", got)
	}
	// 回填必须写回 MAC 所用的 updated_at：GORM 自动刷新时间会让行 MAC 立刻失效。
	if !got.UpdatedAt.Equal(legacy.UpdatedAt) {
		t.Fatalf("backfill bumped updated_at: %v != %v", got.UpdatedAt, legacy.UpdatedAt)
	}
	// 已回填的行不再被重复修改。
	if updated, err := r.UpdateCashflowItemYear(ctx, legacy); err != nil || updated {
		t.Fatalf("second backfill = %v, %v", updated, err)
	}
}
