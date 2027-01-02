package repository

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"gorm.io/gorm/logger"

	"peak/libs/domain"
)

func newRepo(t *testing.T) *Repository {
	t.Helper()
	db, err := domain.OpenDB(domain.DialectSQLite, filepath.Join(t.TempDir(), "repo.db"), logger.Silent)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := domain.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return New(db)
}

func sampleItem(owner string) *domain.LedgerItem {
	now := time.Now().UTC().Truncate(time.Second)
	return &domain.LedgerItem{
		OwnerRef: owner, RowUID: "row-" + owner, Category: domain.LedgerCategoryLiquid,
		Currency: "CNY", RiskType: domain.LedgerRiskCash, KeyVersion: 1, Version: 1,
		NameCipher: []byte("n"), SubCipher: []byte("s"), AmtCipher: []byte("a"),
		NoteCipher: []byte("t"), MemCipher: []byte("m"), RowMAC: []byte("mac"),
		CreatedAt: now, UpdatedAt: now,
	}
}

func TestKeyringLifecycle(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	got, err := r.GetKeyring(ctx, "owner-a")
	if err != nil || got != nil {
		t.Fatalf("missing keyring = %v, %v", got, err)
	}
	key := &domain.LedgerKeyring{OwnerRef: "owner-a", Salt: []byte("0123456789abcdef0123456789abcdef"), KeyVersion: 1}
	if err := r.CreateKeyring(ctx, key); err != nil {
		t.Fatalf("create keyring: %v", err)
	}
	got, err = r.GetKeyring(ctx, "owner-a")
	if err != nil || got == nil || string(got.Salt) != string(key.Salt) {
		t.Fatalf("get keyring = %+v, %v", got, err)
	}
	if err := r.DeleteKeyring(ctx, "owner-a"); err != nil {
		t.Fatalf("delete keyring: %v", err)
	}
	if got, _ = r.GetKeyring(ctx, "owner-a"); got != nil {
		t.Fatal("keyring should be deleted")
	}
}

func TestItemCRUD(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	item := sampleItem("owner-b")

	if err := r.CreateItem(ctx, item); err != nil {
		t.Fatalf("create: %v", err)
	}
	if item.ID == 0 {
		t.Fatal("id not assigned")
	}
	got, err := r.GetItem(ctx, "owner-b", item.ID)
	if err != nil || got == nil || got.RowUID != item.RowUID {
		t.Fatalf("get = %+v, %v", got, err)
	}
	// 跨主体查询视为不存在。
	if other, _ := r.GetItem(ctx, "owner-x", item.ID); other != nil {
		t.Fatal("cross-owner get must be nil")
	}

	if n, err := r.CountItems(ctx, "owner-b"); err != nil || n != 1 {
		t.Fatalf("count = %d, %v", n, err)
	}
	list, err := r.ListItems(ctx, "owner-b")
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %d, %v", len(list), err)
	}

	item.Version = 2
	item.AmtCipher = []byte("a2")
	item.UpdatedAt = item.UpdatedAt.Add(time.Minute)
	ok, err := r.UpdateItem(ctx, item, 1)
	if err != nil || !ok {
		t.Fatalf("update = %v, %v", ok, err)
	}
	// 旧版本再次更新应失配。
	if ok, _ = r.UpdateItem(ctx, item, 1); ok {
		t.Fatal("stale update should not match")
	}
	got, _ = r.GetItem(ctx, "owner-b", item.ID)
	if got.Version != 2 || string(got.AmtCipher) != "a2" {
		t.Fatalf("updated row = %+v", got)
	}

	if err := r.DeleteItem(ctx, got); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if n, _ := r.CountItems(ctx, "owner-b"); n != 0 {
		t.Fatalf("count after delete = %d", n)
	}
}

func TestMemberCRUDAndClearRef(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()

	member := &domain.LedgerMember{
		OwnerRef: "owner-c", RowUID: "mrow", NameCipher: []byte("n"), SortOrder: 0,
		KeyVersion: 1, RowMAC: []byte("m"), CreatedAt: now, UpdatedAt: now,
	}
	if err := r.CreateMember(ctx, member); err != nil {
		t.Fatalf("create member: %v", err)
	}
	got, err := r.GetMember(ctx, "owner-c", member.ID)
	if err != nil || got == nil {
		t.Fatalf("get member = %+v, %v", got, err)
	}
	if other, _ := r.GetMember(ctx, "owner-z", member.ID); other != nil {
		t.Fatal("cross-owner member must be nil")
	}
	if n, _ := r.CountMembers(ctx, "owner-c"); n != 1 {
		t.Fatalf("count members = %d", n)
	}
	members, err := r.ListMembers(ctx, "owner-c")
	if err != nil || len(members) != 1 {
		t.Fatalf("list members = %d, %v", len(members), err)
	}

	member.NameCipher = []byte("n2")
	member.UpdatedAt = now.Add(time.Minute)
	if err := r.UpdateMember(ctx, member); err != nil {
		t.Fatalf("update member: %v", err)
	}

	item := sampleItem("owner-c")
	item.MemberID = &member.ID
	if err := r.CreateItem(ctx, item); err != nil {
		t.Fatalf("create item: %v", err)
	}
	if err := r.ClearMemberRef(ctx, "owner-c", member.ID); err != nil {
		t.Fatalf("clear ref: %v", err)
	}
	gotItem, _ := r.GetItem(ctx, "owner-c", item.ID)
	if gotItem.MemberID != nil {
		t.Fatalf("member_id = %v, want nil", gotItem.MemberID)
	}

	if err := r.DeleteMember(ctx, "owner-c", member.ID); err != nil {
		t.Fatalf("delete member: %v", err)
	}
	if n, _ := r.CountMembers(ctx, "owner-c"); n != 0 {
		t.Fatalf("count after delete = %d", n)
	}
}

func TestSnapshots(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()

	snap := &domain.LedgerSnapshot{OwnerRef: "owner-d", Period: "2026-01", PayloadCipher: []byte("p1"), KeyVersion: 1, UpdatedAt: now}
	if err := r.UpsertSnapshot(ctx, snap); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	got, err := r.GetSnapshot(ctx, "owner-d", "2026-01")
	if err != nil || got == nil || string(got.PayloadCipher) != "p1" {
		t.Fatalf("get snapshot = %+v, %v", got, err)
	}
	// 同一周期覆盖而不是新增。
	snap.PayloadCipher = []byte("p2")
	if err := r.UpsertSnapshot(ctx, snap); err != nil {
		t.Fatalf("re-upsert: %v", err)
	}
	list, err := r.ListSnapshots(ctx, "owner-d", "2026-")
	if err != nil || len(list) != 1 || string(list[0].PayloadCipher) != "p2" {
		t.Fatalf("list snapshots = %+v, %v", list, err)
	}
	// 跨年快照全部列出，按 period 升序。
	prev := &domain.LedgerSnapshot{OwnerRef: "owner-d", Period: "2025-12", PayloadCipher: []byte("p0"), KeyVersion: 1, UpdatedAt: now}
	if err := r.UpsertSnapshot(ctx, prev); err != nil {
		t.Fatalf("upsert prev: %v", err)
	}
	all, err := r.ListAllSnapshots(ctx, "owner-d")
	if err != nil || len(all) != 2 || all[0].Period != "2025-12" || all[1].Period != "2026-01" {
		t.Fatalf("all snapshots = %+v, %v", all, err)
	}
	if missing, _ := r.GetSnapshot(ctx, "owner-d", "2026-02"); missing != nil {
		t.Fatal("missing snapshot must be nil")
	}
}

func TestAuditChain(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	for _, action := range []string{"item.create", "item.update", "item.delete"} {
		if err := r.AppendAudit(ctx, "owner-e", action, "item", "1", "trace"); err != nil {
			t.Fatalf("append %s: %v", action, err)
		}
	}
	logs, err := r.ListAuditLogs(ctx, "owner-e")
	if err != nil || len(logs) != 3 {
		t.Fatalf("logs = %d, %v", len(logs), err)
	}
	if logs[0].PrevHash != "" {
		t.Fatal("first entry prev hash should be empty")
	}
	for i := 1; i < len(logs); i++ {
		if logs[i].PrevHash != logs[i-1].Hash {
			t.Fatalf("chain broken at %d", i)
		}
		if logs[i].Hash == "" {
			t.Fatalf("hash missing at %d", i)
		}
	}
	// 不同主体链相互独立。
	if err := r.AppendAudit(ctx, "owner-f", "item.create", "item", "9", ""); err != nil {
		t.Fatalf("append other owner: %v", err)
	}
	others, _ := r.ListAuditLogs(ctx, "owner-f")
	if len(others) != 1 || others[0].PrevHash != "" {
		t.Fatalf("other owner chain = %+v", others)
	}
}

func TestConsentAndDeletion(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()

	if got, err := r.GetConsent(ctx, "owner-g", "v1"); err != nil || got != nil {
		t.Fatalf("missing consent = %v, %v", got, err)
	}
	consent := &domain.LedgerConsent{OwnerRef: "owner-g", PolicyVersion: "v1", IPHash: "h", ConsentedAt: now}
	if err := r.CreateConsent(ctx, consent); err != nil {
		t.Fatalf("create consent: %v", err)
	}
	// 幂等：重复写入不报错。
	if err := r.CreateConsent(ctx, consent); err != nil {
		t.Fatalf("duplicate consent: %v", err)
	}
	if got, _ := r.GetConsent(ctx, "owner-g", "v1"); got == nil {
		t.Fatal("consent should exist")
	}

	req := &domain.LedgerDeletionRequest{
		OwnerRef: "owner-g", Status: domain.LedgerDeletionPending,
		RequestedAt: now, ExecuteAfter: now.Add(-time.Hour), UpdatedAt: now,
	}
	if err := r.UpsertDeletion(ctx, req); err != nil {
		t.Fatalf("upsert deletion: %v", err)
	}
	due, err := r.ListDueDeletions(ctx, time.Now(), 10)
	if err != nil || len(due) != 1 {
		t.Fatalf("due = %d, %v", len(due), err)
	}

	req.Status = domain.LedgerDeletionCancelled
	if err := r.UpsertDeletion(ctx, req); err != nil {
		t.Fatalf("cancel deletion: %v", err)
	}
	if got, _ := r.GetDeletion(ctx, "owner-g"); got == nil || got.Status != domain.LedgerDeletionCancelled {
		t.Fatalf("deletion = %+v", got)
	}
	if due, _ = r.ListDueDeletions(ctx, time.Now(), 10); len(due) != 0 {
		t.Fatalf("cancelled request should not be due: %d", len(due))
	}
}

func TestPurgeOwner(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	owner := "owner-h"

	if err := r.CreateKeyring(ctx, &domain.LedgerKeyring{OwnerRef: owner, Salt: []byte("salt"), KeyVersion: 1}); err != nil {
		t.Fatalf("keyring: %v", err)
	}
	if err := r.CreateItem(ctx, sampleItem(owner)); err != nil {
		t.Fatalf("item: %v", err)
	}
	now := time.Now().UTC()
	if err := r.CreateMember(ctx, &domain.LedgerMember{OwnerRef: owner, RowUID: "r", SortOrder: 0, KeyVersion: 1, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("member: %v", err)
	}
	if err := r.UpsertSnapshot(ctx, &domain.LedgerSnapshot{OwnerRef: owner, Period: "2026-01", PayloadCipher: []byte("p"), KeyVersion: 1, UpdatedAt: now}); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if err := r.AppendAudit(ctx, owner, "item.create", "item", "1", ""); err != nil {
		t.Fatalf("audit: %v", err)
	}
	if err := r.CreateConsent(ctx, &domain.LedgerConsent{OwnerRef: owner, PolicyVersion: "v1", ConsentedAt: now}); err != nil {
		t.Fatalf("consent: %v", err)
	}
	if err := r.CreateCashflowAutoRecord(ctx, &domain.LedgerCashflowAutoRecord{
		OwnerRef: owner, ItemID: 1, Month: "2026-01", CreatedAt: now,
	}); err != nil {
		t.Fatalf("cashflow auto record: %v", err)
	}
	if err := r.UpsertDeletion(ctx, &domain.LedgerDeletionRequest{OwnerRef: owner, Status: domain.LedgerDeletionPending, RequestedAt: now, ExecuteAfter: now}); err != nil {
		t.Fatalf("deletion: %v", err)
	}

	if err := r.PurgeOwner(ctx, owner); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if keyring, _ := r.GetKeyring(ctx, owner); keyring != nil {
		t.Fatal("keyring must be purged")
	}
	if n, _ := r.CountItems(ctx, owner); n != 0 {
		t.Fatalf("items left: %d", n)
	}
	if logs, _ := r.ListAuditLogs(ctx, owner); len(logs) != 0 {
		t.Fatalf("audit left: %d", len(logs))
	}
	if marks, _ := r.ListCashflowAutoRecords(ctx, owner, "2026"); len(marks) != 0 {
		t.Fatalf("cashflow auto marks left: %d", len(marks))
	}
}

func TestTransactionRollback(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	err := r.Transaction(ctx, func(tx *Repository) error {
		if err := tx.CreateItem(ctx, sampleItem("owner-i")); err != nil {
			return err
		}
		return context.Canceled
	})
	if err == nil {
		t.Fatal("transaction should return error")
	}
	if n, _ := r.CountItems(ctx, "owner-i"); n != 0 {
		t.Fatalf("rollback failed, items = %d", n)
	}
}

func TestDeleteAllItems(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	if err := r.CreateItem(ctx, sampleItem("owner-j")); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := r.DeleteAllItems(ctx, "owner-j"); err != nil {
		t.Fatalf("delete all: %v", err)
	}
	if n, _ := r.CountItems(ctx, "owner-j"); n != 0 {
		t.Fatalf("items left = %d", n)
	}
}

func TestClearLedgerDataPreservesPrivacyRecords(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	owner := "owner-clear"
	now := time.Now().UTC().Truncate(time.Microsecond)

	if err := r.CreateKeyring(ctx, &domain.LedgerKeyring{OwnerRef: owner, Salt: []byte("salt"), KeyVersion: 1}); err != nil {
		t.Fatalf("keyring: %v", err)
	}
	if err := r.CreateItem(ctx, sampleItem(owner)); err != nil {
		t.Fatalf("item: %v", err)
	}
	if err := r.CreateItem(ctx, sampleItem("owner-other")); err != nil {
		t.Fatalf("other item: %v", err)
	}
	if err := r.CreateMember(ctx, &domain.LedgerMember{OwnerRef: owner, RowUID: "m", KeyVersion: 1, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("member: %v", err)
	}
	if err := r.UpsertSnapshot(ctx, &domain.LedgerSnapshot{OwnerRef: owner, Period: "2026-01", PayloadCipher: []byte("p"), KeyVersion: 1, UpdatedAt: now}); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if err := r.UpsertValuation(ctx, &domain.LedgerValuation{
		OwnerRef: owner, RowUID: "v", ValueDate: "2026-01-01", ValueCipher: []byte("a"),
		KeyVersion: 1, RowMAC: []byte("m"), CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("valuation: %v", err)
	}
	if err := r.CreateCashFlow(ctx, &domain.LedgerCashFlow{
		OwnerRef: owner, RowUID: "f", FlowDate: "2026-01-01", Direction: domain.LedgerFlowIn,
		AmountCipher: []byte("a"), NoteCipher: []byte("n"), KeyVersion: 1, RowMAC: []byte("m"),
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("cash flow: %v", err)
	}
	if err := r.CreateCashflowItem(ctx, &domain.LedgerCashflowItem{
		OwnerRef: owner, RowUID: "ci", Year: "2026", Direction: domain.CashflowDirectionIncome,
		Kind: domain.CashflowKindSalary, Frequency: domain.CashflowFrequencyMonthly,
		NameCipher: []byte("n"), AmountCipher: []byte("a"), KeyVersion: 1, Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("cashflow item: %v", err)
	}
	if err := r.CreateCashflowEntry(ctx, &domain.LedgerCashflowEntry{
		OwnerRef: owner, RowUID: "ce", ItemID: 1, Direction: domain.CashflowDirectionIncome,
		Month: "2026-01", AmountCipher: []byte("a"), NoteCipher: []byte("n"),
		KeyVersion: 1, Version: 1, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("cashflow entry: %v", err)
	}
	if err := r.CreateCashflowAutoRecord(ctx, &domain.LedgerCashflowAutoRecord{
		OwnerRef: owner, ItemID: 1, Month: "2026-01", CreatedAt: now,
	}); err != nil {
		t.Fatalf("auto record: %v", err)
	}
	if err := r.CreateAsset(ctx, &domain.LedgerPortfolioAsset{
		OwnerRef: owner, RowUID: "asset-row", Symbol: "600519",
		AliasCipher: []byte("alias"), Kind: domain.LedgerAssetStock,
		Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY,
		KeyVersion: 1, RowMAC: []byte("mac"), CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("asset: %v", err)
	}
	if err := r.CreateTrade(ctx, &domain.LedgerTrade{
		OwnerRef: owner, RowUID: "trade-row", Symbol: "600519",
		TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		Status: domain.LedgerTradeConfirmed, SharesCipher: []byte("shares"),
		PriceCipher: []byte("price"), FeeCipher: []byte("fee"),
		AmountCipher: []byte("amount"), NoteCipher: []byte("note"),
		KeyVersion: 1, RowMAC: []byte("mac"), CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("trade: %v", err)
	}
	if err := r.UpsertCashAccount(ctx, &domain.LedgerCashAccount{
		OwnerRef: owner, RowUID: "cash-row", Currency: domain.LedgerCurrencyCNY,
		OpeningDate: "2026-01-01", OpeningCipher: []byte("opening"),
		KeyVersion: 1, RowMAC: []byte("mac"), CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("cash account: %v", err)
	}
	if err := r.CreateCashAdjustment(ctx, &domain.LedgerCashAdjustment{
		OwnerRef: owner, RowUID: "adjust-row", Symbol: "600519",
		Kind: domain.LedgerCashDividend, AdjustDate: "2026-01-06",
		AmountCipher: []byte("amount"), NoteCipher: []byte("note"),
		KeyVersion: 1, RowMAC: []byte("mac"), CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("cash adjustment: %v", err)
	}
	if err := r.CreateShareAdjustment(ctx, &domain.LedgerShareAdjustment{
		OwnerRef: owner, RowUID: "share-row", Symbol: "600519",
		Kind: domain.LedgerShareAdjustMerge, AdjustDate: "2026-01-07",
		RatioFromCipher: []byte("from"), RatioToCipher: []byte("to"),
		NoteCipher: []byte("note"), KeyVersion: 1, RowMAC: []byte("mac"),
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("share adjustment: %v", err)
	}
	if err := r.AppendAudit(ctx, owner, "item.create", "item", "1", ""); err != nil {
		t.Fatalf("audit: %v", err)
	}
	if err := r.CreateConsent(ctx, &domain.LedgerConsent{OwnerRef: owner, PolicyVersion: "v1", ConsentedAt: now}); err != nil {
		t.Fatalf("consent: %v", err)
	}
	if err := r.UpsertDeletion(ctx, &domain.LedgerDeletionRequest{OwnerRef: owner, Status: domain.LedgerDeletionPending, RequestedAt: now, ExecuteAfter: now}); err != nil {
		t.Fatalf("deletion: %v", err)
	}

	if err := r.ClearLedgerData(ctx, owner); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if n, _ := r.CountItems(ctx, owner); n != 0 {
		t.Fatalf("items left: %d", n)
	}
	if n, _ := r.CountMembers(ctx, owner); n != 0 {
		t.Fatalf("members left: %d", n)
	}
	if snaps, _ := r.ListAllSnapshots(ctx, owner); len(snaps) != 0 {
		t.Fatalf("snapshots left: %d", len(snaps))
	}
	if n, _ := r.CountValuations(ctx, owner); n != 0 {
		t.Fatalf("valuations left: %d", n)
	}
	if n, _ := r.CountCashFlows(ctx, owner); n != 0 {
		t.Fatalf("cash flows left: %d", n)
	}
	if rows, _ := r.ListCashflowItems(ctx, owner); len(rows) != 0 {
		t.Fatalf("cashflow items left: %d", len(rows))
	}
	if rows, _ := r.ListAllCashflowEntries(ctx, owner); len(rows) != 0 {
		t.Fatalf("cashflow entries left: %d", len(rows))
	}
	if rows, _ := r.ListCashflowAutoRecords(ctx, owner, "2026"); len(rows) != 0 {
		t.Fatalf("auto records left: %d", len(rows))
	}
	if rows, _ := r.ListAssets(ctx, owner, true); len(rows) != 0 {
		t.Fatalf("portfolio assets left: %d", len(rows))
	}
	if rows, _ := r.ListTrades(ctx, owner); len(rows) != 0 {
		t.Fatalf("trades left: %d", len(rows))
	}
	if rows, _ := r.ListCashAccounts(ctx, owner); len(rows) != 0 {
		t.Fatalf("cash accounts left: %d", len(rows))
	}
	if rows, _ := r.ListCashAdjustments(ctx, owner); len(rows) != 0 {
		t.Fatalf("cash adjustments left: %d", len(rows))
	}
	if rows, _ := r.ListShareAdjustments(ctx, owner); len(rows) != 0 {
		t.Fatalf("share adjustments left: %d", len(rows))
	}
	if other, _ := r.CountItems(ctx, "owner-other"); other != 1 {
		t.Fatalf("other owner items = %d, want 1", other)
	}
	if keyring, _ := r.GetKeyring(ctx, owner); keyring == nil {
		t.Fatal("keyring must be preserved")
	}
	if consent, _ := r.GetConsent(ctx, owner, "v1"); consent == nil {
		t.Fatal("consent must be preserved")
	}
	if deletion, _ := r.GetDeletion(ctx, owner); deletion == nil {
		t.Fatal("deletion request must be preserved")
	}
	if logs, _ := r.ListAuditLogs(ctx, owner); len(logs) == 0 {
		t.Fatal("audit logs must be preserved")
	}
}

func TestValuationCRUDAndUpsert(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	row := &domain.LedgerValuation{
		OwnerRef: "owner-v", RowUID: "v1", ValueDate: "2020-01-01", ValueCipher: []byte("a"),
		KeyVersion: 1, RowMAC: []byte("mac"), CreatedAt: now, UpdatedAt: now,
	}
	if err := r.UpsertValuation(ctx, row); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	// 同日再次写入：覆盖密文与行标识，记录数仍为 1。
	row.RowUID = "v2"
	row.ValueCipher = []byte("b")
	row.UpdatedAt = now.Add(time.Minute)
	if err := r.UpsertValuation(ctx, row); err != nil {
		t.Fatalf("upsert overwrite: %v", err)
	}
	if n, err := r.CountValuations(ctx, "owner-v"); err != nil || n != 1 {
		t.Fatalf("count = %d, %v", n, err)
	}
	got, err := r.GetValuationByDate(ctx, "owner-v", "2020-01-01")
	if err != nil || got == nil || got.RowUID != "v2" || string(got.ValueCipher) != "b" {
		t.Fatalf("get by date = %+v, %v", got, err)
	}
	if other, _ := r.GetValuation(ctx, "owner-x", got.ID); other != nil {
		t.Fatal("cross-owner valuation must be nil")
	}
	list, err := r.ListValuations(ctx, "owner-v")
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %d, %v", len(list), err)
	}
	if err := r.DeleteValuation(ctx, "owner-v", got.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if n, _ := r.CountValuations(ctx, "owner-v"); n != 0 {
		t.Fatalf("valuations left = %d", n)
	}
}

func TestInsurancePolicyCRUD(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	memberID := uint64(3)
	row := &domain.LedgerInsurancePolicy{
		OwnerRef: "owner-p", RowUID: "row-p", MemberID: &memberID,
		Category: "medical", Frequency: "yearly",
		NameCipher: []byte("n"), CompanyCipher: []byte("c"),
		InsuredCipher: []byte("i"), PremiumCipher: []byte("p"),
		KeyVersion: 1, Version: 1, RowMAC: []byte("mac"),
		CreatedAt: now, UpdatedAt: now,
	}
	if err := r.CreateInsurancePolicy(ctx, row); err != nil || row.ID == 0 {
		t.Fatalf("create policy = %v, id=%d", err, row.ID)
	}
	got, err := r.GetInsurancePolicy(ctx, "owner-p", row.ID)
	if err != nil || got == nil || got.RowUID != "row-p" || got.MemberID == nil || *got.MemberID != memberID {
		t.Fatalf("get policy = %+v, %v", got, err)
	}
	if other, _ := r.GetInsurancePolicy(ctx, "owner-q", row.ID); other != nil {
		t.Fatal("cross-owner get must be nil")
	}
	list, err := r.ListInsurancePolicies(ctx, "owner-p")
	if err != nil || len(list) != 1 {
		t.Fatalf("list policies = %+v, %v", list, err)
	}
	if n, err := r.CountInsurancePolicies(ctx, "owner-p"); err != nil || n != 1 {
		t.Fatalf("count policies = %d, %v", n, err)
	}

	got.Category = "life"
	got.Frequency = "monthly"
	got.Version = 2
	got.RowMAC = []byte("mac2")
	got.UpdatedAt = now.Add(time.Minute)
	ok, err := r.UpdateInsurancePolicy(ctx, got, 1)
	if err != nil || !ok {
		t.Fatalf("update policy = %v, %v", ok, err)
	}
	stale, err := r.UpdateInsurancePolicy(ctx, got, 1)
	if err != nil || stale {
		t.Fatalf("stale update policy = %v, %v", stale, err)
	}
	reloaded, err := r.GetInsurancePolicy(ctx, "owner-p", row.ID)
	if err != nil || reloaded == nil || reloaded.Category != "life" || reloaded.Version != 2 {
		t.Fatalf("reloaded policy = %+v, %v", reloaded, err)
	}

	if err := r.DeleteInsurancePolicy(ctx, "owner-p", row.ID); err != nil {
		t.Fatalf("delete policy: %v", err)
	}
	if list, _ := r.ListInsurancePolicies(ctx, "owner-p"); len(list) != 0 {
		t.Fatalf("policies after delete = %+v", list)
	}
	if err := r.ClearLedgerData(ctx, "owner-p"); err != nil {
		t.Fatalf("clear ledger data: %v", err)
	}
}

func TestCashFlowCRUD(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	rows := []*domain.LedgerCashFlow{
		{OwnerRef: "owner-f", RowUID: "f2", FlowDate: "2021-01-01", Direction: domain.LedgerFlowOut, AmountCipher: []byte("a"), NoteCipher: []byte("n"), KeyVersion: 1, RowMAC: []byte("m"), CreatedAt: now, UpdatedAt: now},
		{OwnerRef: "owner-f", RowUID: "f1", FlowDate: "2020-01-01", Direction: domain.LedgerFlowIn, AmountCipher: []byte("b"), NoteCipher: []byte("n"), KeyVersion: 1, RowMAC: []byte("m"), CreatedAt: now, UpdatedAt: now},
	}
	for _, row := range rows {
		if err := r.CreateCashFlow(ctx, row); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	if n, err := r.CountCashFlows(ctx, "owner-f"); err != nil || n != 2 {
		t.Fatalf("count = %d, %v", n, err)
	}
	list, err := r.ListCashFlows(ctx, "owner-f")
	if err != nil || len(list) != 2 || list[0].FlowDate != "2020-01-01" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	got, err := r.GetCashFlow(ctx, "owner-f", list[1].ID)
	if err != nil || got == nil || got.RowUID != "f2" {
		t.Fatalf("get = %+v, %v", got, err)
	}
	if other, _ := r.GetCashFlow(ctx, "owner-x", list[1].ID); other != nil {
		t.Fatal("cross-owner cash flow must be nil")
	}
	if err := r.DeleteCashFlow(ctx, "owner-f", list[0].ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if n, _ := r.CountCashFlows(ctx, "owner-f"); n != 1 {
		t.Fatalf("cash flows left = %d", n)
	}
}

func TestPurgeOwnerRemovesReturnsData(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	if err := r.UpsertValuation(ctx, &domain.LedgerValuation{
		OwnerRef: "owner-p", RowUID: "v", ValueDate: "2020-01-01", ValueCipher: []byte("a"),
		KeyVersion: 1, RowMAC: []byte("m"), CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("valuation: %v", err)
	}
	if err := r.CreateCashFlow(ctx, &domain.LedgerCashFlow{
		OwnerRef: "owner-p", RowUID: "f", FlowDate: "2020-01-01", Direction: domain.LedgerFlowIn,
		AmountCipher: []byte("a"), NoteCipher: []byte("n"), KeyVersion: 1, RowMAC: []byte("m"),
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("cash flow: %v", err)
	}

	if err := r.PurgeOwner(ctx, "owner-p"); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if n, _ := r.CountValuations(ctx, "owner-p"); n != 0 {
		t.Fatalf("valuations left = %d", n)
	}
	if n, _ := r.CountCashFlows(ctx, "owner-p"); n != 0 {
		t.Fatalf("cash flows left = %d", n)
	}
}

func TestFxRateUpsertListLatest(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()
	rows := []domain.LedgerFxRate{
		{Quote: "USD", RateDate: "2026-12-01", RateMicros: 7_000_000, Source: "test", FetchedAt: now},
		{Quote: "USD", RateDate: "2026-12-03", RateMicros: 7_200_000, Source: "test", FetchedAt: now},
		{Quote: "EUR", RateDate: "2026-12-02", RateMicros: 7_800_000, Source: "test", FetchedAt: now},
	}
	if err := r.UpsertFxRates(ctx, rows); err != nil {
		t.Fatalf("upsert fx: %v", err)
	}
	// 幂等覆盖同一 (quote, rate_date)。
	if err := r.UpsertFxRates(ctx, []domain.LedgerFxRate{
		{Quote: "USD", RateDate: "2026-12-01", RateMicros: 7_050_000, Source: "test2", FetchedAt: now},
	}); err != nil {
		t.Fatalf("re-upsert fx: %v", err)
	}
	list, err := r.ListFxRates(ctx, []string{"USD", "EUR"}, "2026-12-01", "2026-12-03")
	if err != nil || len(list) != 3 || list[1].RateMicros != 7_050_000 {
		t.Fatalf("list fx = %+v, %v", list, err)
	}
	if empty, err := r.ListFxRates(ctx, nil, "2026-12-01", "2026-12-03"); err != nil || empty != nil {
		t.Fatalf("empty quotes = %+v, %v", empty, err)
	}
	if err := r.UpsertFxRates(ctx, nil); err != nil {
		t.Fatalf("upsert empty: %v", err)
	}
	latest, err := r.LatestFxRates(ctx, []string{"USD", "EUR", "JPY"})
	if err != nil || len(latest) != 2 {
		t.Fatalf("latest fx = %+v, %v", latest, err)
	}
	if latest[0].Quote != "USD" || latest[0].RateDate != "2026-12-03" || latest[1].Quote != "EUR" {
		t.Fatalf("latest = %+v", latest)
	}
}
