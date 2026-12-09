package repository

import (
	"context"
	"testing"
	"time"

	"peak/libs/domain"
)

func sampleIncome(owner, year, date string) *domain.LedgerIncomeEntry {
	now := time.Now().UTC().Truncate(time.Second)
	return &domain.LedgerIncomeEntry{
		OwnerRef: owner, RowUID: "income-" + date, Year: year, OccurDate: date,
		Direction: domain.LedgerIncomeDirectionExpense, Category: domain.LedgerIncomeCategoryFixedExpense,
		SubCipher: []byte("s"), AmtCipher: []byte("a"), NoteCipher: []byte("n"),
		KeyVersion: 1, Version: 1, RowMAC: []byte("mac"), CreatedAt: now, UpdatedAt: now,
	}
}

func TestIncomeEntryLifecycle(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	if n, err := r.CountIncomeEntries(ctx, "owner-a"); err != nil || n != 0 {
		t.Fatalf("initial count = %d, %v", n, err)
	}
	row := sampleIncome("owner-a", "2026", "2026-03-01")
	if err := r.CreateIncomeEntry(ctx, row); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := r.CreateIncomeEntry(ctx, sampleIncome("owner-a", "2026", "2026-01-01")); err != nil {
		t.Fatalf("create second: %v", err)
	}
	if err := r.CreateIncomeEntry(ctx, sampleIncome("owner-a", "2025", "2025-12-01")); err != nil {
		t.Fatalf("create other year: %v", err)
	}
	if err := r.CreateIncomeEntry(ctx, sampleIncome("owner-b", "2026", "2026-02-01")); err != nil {
		t.Fatalf("create other owner: %v", err)
	}

	list, err := r.ListIncomeEntries(ctx, "owner-a", "2026")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 || list[0].OccurDate != "2026-01-01" {
		t.Fatalf("list = %+v", list)
	}
	all, err := r.ListAllIncomeEntries(ctx, "owner-a")
	if err != nil || len(all) != 3 {
		t.Fatalf("all = %d, %v", len(all), err)
	}
	if n, err := r.CountIncomeEntries(ctx, "owner-a"); err != nil || n != 3 {
		t.Fatalf("count = %d, %v", n, err)
	}

	got, err := r.GetIncomeEntry(ctx, "owner-a", row.ID)
	if err != nil || got == nil || got.Year != "2026" {
		t.Fatalf("get = %+v, %v", got, err)
	}
	if miss, err := r.GetIncomeEntry(ctx, "owner-b", row.ID); err != nil || miss != nil {
		t.Fatalf("cross-owner get = %+v, %v", miss, err)
	}

	got.SubCipher = []byte("s2")
	got.Version = 2
	got.UpdatedAt = got.UpdatedAt.Add(time.Second)
	ok, err := r.UpdateIncomeEntry(ctx, got, 1)
	if err != nil || !ok {
		t.Fatalf("update = %v, %v", ok, err)
	}
	if stale, err := r.UpdateIncomeEntry(ctx, got, 1); err != nil || stale {
		t.Fatalf("stale update = %v, %v", stale, err)
	}

	if err := r.DeleteIncomeEntry(ctx, "owner-a", row.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if miss, err := r.GetIncomeEntry(ctx, "owner-a", row.ID); err != nil || miss != nil {
		t.Fatalf("after delete = %+v, %v", miss, err)
	}
	if n, err := r.CountIncomeEntries(ctx, "owner-a"); err != nil || n != 2 {
		t.Fatalf("count after delete = %d, %v", n, err)
	}
}
