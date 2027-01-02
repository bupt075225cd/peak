package service

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm/logger"

	"peak/apps/asset-service/internal/repository"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
	"peak/libs/security"
)

// testExportPassphrase 服务层测试共用的导出口令。
const testExportPassphrase = "test-pass-123"

func newService(t *testing.T) (*Service, *repository.Repository) {
	t.Helper()
	db, err := domain.OpenDB(domain.DialectSQLite, filepath.Join(t.TempDir(), "svc.db"), logger.Silent)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := domain.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	keys, err := security.LoadKeys(security.KeyConfig{AllowDev: true})
	if err != nil {
		t.Fatalf("keys: %v", err)
	}
	repo := repository.New(db)
	// 限流阈值放大，避免通用测试受导出/导入限频影响；专项测试单独构造服务。
	return New(repo, keys, Options{ReauthWindow: time.Minute, MaxItems: 3, DeletionGraceDays: 7,
		ExportRatePerMinute: 1000, ImportRatePerMinute: 1000}), repo
}

func consented(t *testing.T, svc *Service) (context.Context, string) {
	t.Helper()
	ctx := context.Background()
	owner := svc.OwnerRef(1)
	if _, err := svc.AcceptConsent(ctx, owner, domain.LedgerConsentPolicyVersion, "127.0.0.1", "trace"); err != nil {
		t.Fatalf("consent: %v", err)
	}
	return ctx, owner
}

func validInput() ItemInput {
	return ItemInput{
		Name: "招商银行活期", Category: domain.LedgerCategoryLiquid, SubType: "bank_current",
		AmountCents: 2_200_000, Currency: domain.LedgerCurrencyCNY, RiskType: domain.LedgerRiskCash,
	}
}

func TestOwnerRefStable(t *testing.T) {
	svc, _ := newService(t)
	first := svc.OwnerRef(7)
	second := svc.OwnerRef(7)
	other := svc.OwnerRef(8)
	if first != second || first == other {
		t.Fatal("owner ref must be stable and unique")
	}
	if svc.ReauthWindow() != time.Minute {
		t.Fatalf("reauth window = %v", svc.ReauthWindow())
	}
}

func TestMetaAndConsentFlow(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	owner := svc.OwnerRef(2)

	meta, err := svc.Meta(ctx, owner)
	if err != nil {
		t.Fatalf("meta: %v", err)
	}
	if !meta.ConsentRequired || meta.ConsentPolicyVersion == "" || len(meta.Categories) != 5 {
		t.Fatalf("meta = %+v", meta)
	}
	if _, err := svc.Summary(ctx, owner, nil); bizerr.CodeOf(err) != bizerr.CodeForbidden {
		t.Fatalf("summary before consent err = %v", err)
	}

	status, err := svc.ConsentStatus(ctx, owner)
	if err != nil || !status.Required {
		t.Fatalf("consent status = %+v, %v", status, err)
	}
	if _, err := svc.AcceptConsent(ctx, owner, "outdated-version", "ip", "t"); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("stale policy version err = %v", err)
	}
	accepted, err := svc.AcceptConsent(ctx, owner, domain.LedgerConsentPolicyVersion, "ip", "t")
	if err != nil || accepted.Required || accepted.ConsentedAt == nil {
		t.Fatalf("accepted = %+v, %v", accepted, err)
	}
	meta, _ = svc.Meta(ctx, owner)
	if meta.ConsentRequired {
		t.Fatal("consent should no longer be required")
	}
}

func TestValidation(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)

	cases := []struct {
		name string
		mut  func(*ItemInput)
	}{
		{"empty name", func(in *ItemInput) { in.Name = "  " }},
		{"zero amount", func(in *ItemInput) { in.AmountCents = 0 }},
		{"too large", func(in *ItemInput) { in.AmountCents = MaxAmountCents + 1 }},
		{"bad category", func(in *ItemInput) { in.Category = "unknown" }},
		{"bad subtype", func(in *ItemInput) { in.SubType = "mortgage" }},
		{"bad currency", func(in *ItemInput) { in.Currency = "BTC" }},
		{"bad risk", func(in *ItemInput) { in.RiskType = "wild" }},
		{"long note", func(in *ItemInput) { in.Note = strings.Repeat("好", MaxNoteLen+1) }},
		{"id card", func(in *ItemInput) { in.Name = "身份证 110101199003072316" }},
	}
	for _, tc := range cases {
		in := validInput()
		tc.mut(&in)
		if _, err := svc.CreateItem(ctx, owner, "t", in); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("%s: err = %v, want invalid argument", tc.name, err)
		}
	}
}

func TestItemLifecycleAndAggregation(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)

	in := validInput()
	created, err := svc.CreateItem(ctx, owner, "t", in)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Name != in.Name || created.AmountCents != in.AmountCents || created.Version != 1 {
		t.Fatalf("created = %+v", created)
	}

	liability := validInput()
	liability.Name = "房屋贷款"
	liability.Category = domain.LedgerCategoryLiability
	liability.SubType = "mortgage"
	liability.AmountCents = 1_528_000_00
	if _, err := svc.CreateItem(ctx, owner, "t", liability); err != nil {
		t.Fatalf("create liability: %v", err)
	}

	summary, err := svc.Summary(ctx, owner, nil)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if summary.TotalAssetCents != in.AmountCents || summary.TotalLiabilityCents != liability.AmountCents {
		t.Fatalf("summary totals = %+v", summary)
	}
	if summary.NetAssetCents != summary.TotalAssetCents-summary.TotalLiabilityCents {
		t.Fatal("net asset mismatch")
	}
	if summary.ItemCount != 2 || summary.UpdatedAt.IsZero() {
		t.Fatalf("summary = %+v", summary)
	}

	list, err := svc.ListItems(ctx, owner, ItemFilter{Category: domain.LedgerCategoryLiability})
	if err != nil || list.Total != 1 || list.SumCents != -liability.AmountCents {
		t.Fatalf("filtered list = %+v, %v", list, err)
	}
	// 不筛选时合计为扣减负债后的净额。
	list, err = svc.ListItems(ctx, owner, ItemFilter{})
	if err != nil || list.SumCents != in.AmountCents-liability.AmountCents {
		t.Fatalf("net sum = %+v, %v", list, err)
	}
	if list.CategoryCounts[domain.LedgerCategoryLiquid] != 1 {
		t.Fatalf("category counts = %+v", list.CategoryCounts)
	}
	// 关键词在解密后匹配。
	list, _ = svc.ListItems(ctx, owner, ItemFilter{Keyword: "招商"})
	if list.Total != 1 {
		t.Fatalf("keyword total = %d", list.Total)
	}
	// 越界分页返回空切片而非 panic。
	list, _ = svc.ListItems(ctx, owner, ItemFilter{Offset: 99, Limit: 200})
	if list.Total != 2 || len(list.Items) != 0 {
		t.Fatalf("paged list = %+v", list)
	}

	// 版本冲突。
	update := UpdateInput{ItemInput: in, Version: 1}
	update.AmountCents = 3_000_000
	if _, err := svc.UpdateItem(ctx, owner, "t", created.ID, update); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := svc.UpdateItem(ctx, owner, "t", created.ID, update); bizerr.CodeOf(err) != bizerr.CodeConflict {
		t.Fatalf("stale update err = %v", err)
	}
	// 越权/不存在。
	if _, err := svc.UpdateItem(ctx, owner, "t", 9999, update); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("missing update err = %v", err)
	}
	if err := svc.DeleteItem(ctx, owner, "t", 9999); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("missing delete err = %v", err)
	}
	if err := svc.DeleteItem(ctx, owner, "t", created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

func TestItemLimit(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	for i := 0; i < 3; i++ {
		if _, err := svc.CreateItem(ctx, owner, "t", validInput()); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	if _, err := svc.CreateItem(ctx, owner, "t", validInput()); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("limit err = %v", err)
	}
}

func TestSnapshotsAndYearValidation(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	svc.now = func() time.Time { return time.Date(2025, 12, 15, 10, 0, 0, 0, time.UTC) }
	if _, err := svc.CreateItem(ctx, owner, "t", validInput()); err != nil {
		t.Fatalf("create: %v", err)
	}
	snaps, err := svc.Snapshots(ctx, owner, "2025")
	if err != nil || len(snaps) != 1 {
		t.Fatalf("snapshots = %d, %v", len(snaps), err)
	}
	if snaps[0].Payload.TotalAssetCents != validInput().AmountCents {
		t.Fatalf("snapshot payload = %+v", snaps[0].Payload)
	}
	if _, err := svc.Snapshots(ctx, owner, "26"); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("bad year err = %v", err)
	}
	// 默认年份取当前时间所在年度。
	if snaps, err := svc.Snapshots(ctx, owner, ""); err != nil || len(snaps) != 1 {
		t.Fatalf("default year: %v, len=%d", err, len(snaps))
	}
	// 记账以来：跨月/跨年快照全部返回（按 period 升序）。
	svc.now = func() time.Time { return time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC) }
	if _, err := svc.CreateItem(ctx, owner, "t", validInput()); err != nil {
		t.Fatalf("create jan: %v", err)
	}
	svc.now = func() time.Time { return time.Date(2026, 2, 15, 10, 0, 0, 0, time.UTC) }
	if _, err := svc.CreateItem(ctx, owner, "t", validInput()); err != nil {
		t.Fatalf("create feb: %v", err)
	}
	all, err := svc.Snapshots(ctx, owner, "all")
	if err != nil || len(all) != 3 {
		t.Fatalf("all snapshots = %d, %v", len(all), err)
	}
	if all[0].Period != "2025-12" || all[1].Period != "2026-01" || all[2].Period != "2026-02" {
		t.Fatalf("all periods = %+v", all)
	}
	if all[2].Payload.TotalAssetCents != 3*validInput().AmountCents {
		t.Fatalf("latest snapshot payload = %+v", all[2].Payload)
	}
}

func TestSummaryMoneyBuckets(t *testing.T) {
	svc, _ := newService(t)
	svc.opts.MaxItems = 10
	ctx, owner := consented(t, svc)
	create := func(category, subType, risk string, amount int64) {
		t.Helper()
		in := validInput()
		in.Name = subType
		in.Category = category
		in.SubType = subType
		in.RiskType = risk
		in.AmountCents = amount
		if _, err := svc.CreateItem(ctx, owner, "t", in); err != nil {
			t.Fatalf("create %s: %v", subType, err)
		}
	}
	create(domain.LedgerCategoryLiquid, "bank_current", domain.LedgerRiskCash, 100)
	create(domain.LedgerCategoryLiquid, "bank_deposit", domain.LedgerRiskStable, 200)
	// 投资理财由收益页自动核算，这里用其他分类的风险标记验证分桶。
	create(domain.LedgerCategoryReceivable, "loan_out", domain.LedgerRiskLong, 300)
	create(domain.LedgerCategoryReceivable, "other_receivable", domain.LedgerRiskLong, 400)
	// 固定类资产不进入四笔钱分桶，但在资产趋势快照中单独成桶。
	create(domain.LedgerCategoryFixed, "house_self", domain.LedgerRiskFixed, 600)
	// 未标记风险的其他资产与负债不计入四笔钱。
	create(domain.LedgerCategoryLiquid, "wallet_app", domain.LedgerRiskNone, 50)
	create(domain.LedgerCategoryLiability, "mortgage", domain.LedgerRiskNone, 1000)

	summary, err := svc.Summary(ctx, owner, nil)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	want := []struct {
		key    string
		label  string
		amount int64
		count  int
	}{
		{domain.LedgerRiskCash, "活钱", 100, 1},
		{domain.LedgerRiskStable, "稳健", 200, 1},
		{domain.LedgerRiskLong, "长期", 700, 2},
		{"insurance", "保险", 0, 0},
	}
	if len(summary.MoneyBuckets) != len(want) {
		t.Fatalf("buckets = %+v", summary.MoneyBuckets)
	}
	for i, w := range want {
		got := summary.MoneyBuckets[i]
		if got.Key != w.key || got.Label != w.label || got.AmountCents != w.amount || got.Count != w.count {
			t.Fatalf("bucket[%d] = %+v, want %+v", i, got, w)
		}
	}

	// 快照明细以标记的资产类型为基础，未标记资产归入其他，负债单列。
	snaps, err := svc.Snapshots(ctx, owner, "all")
	if err != nil || len(snaps) == 0 {
		t.Fatalf("snapshots = %d, %v", len(snaps), err)
	}
	breakdown := map[string]SnapshotBreakdown{}
	for _, row := range snaps[len(snaps)-1].Payload.Breakdown {
		breakdown[row.Category] = row
	}
	wantBreakdown := map[string]struct {
		label  string
		amount int64
		count  int
	}{
		domain.LedgerRiskCash:          {"活钱", 100, 1},
		domain.LedgerRiskStable:        {"稳健", 200, 1},
		domain.LedgerRiskLong:          {"长期", 700, 2},
		domain.LedgerRiskFixed:         {"固定", 600, 1},
		domain.LedgerSnapshotOther:     {"其他", 50, 1},
		domain.LedgerCategoryLiability: {"负债", 1000, 1},
	}
	if len(breakdown) != len(wantBreakdown) {
		t.Fatalf("breakdown = %+v", snaps[len(snaps)-1].Payload.Breakdown)
	}
	for key, wantRow := range wantBreakdown {
		got, ok := breakdown[key]
		if !ok || got.Label != wantRow.label || got.AmountCents != wantRow.amount || got.Count != wantRow.count {
			t.Fatalf("breakdown[%s] = %+v, want %+v", key, got, wantRow)
		}
	}
}

func TestMemberLifecycle(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)

	if _, err := svc.CreateMember(ctx, owner, "t", "  "); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("empty member err = %v", err)
	}
	if _, err := svc.CreateMember(ctx, owner, "t", "110101199003072316"); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("id card member err = %v", err)
	}
	member, err := svc.CreateMember(ctx, owner, "t", "配偶")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}
	list, err := svc.ListMembers(ctx, owner)
	if err != nil || len(list) != 1 || list[0].Name != "配偶" {
		t.Fatalf("members = %+v, %v", list, err)
	}

	in := validInput()
	in.MemberID = &member.ID
	item, err := svc.CreateItem(ctx, owner, "t", in)
	if err != nil || item.MemberName != "配偶" {
		t.Fatalf("item with member = %+v, %v", item, err)
	}
	// 不存在的成员。
	missing := uint64(9999)
	bad := validInput()
	bad.MemberID = &missing
	if _, err := svc.CreateItem(ctx, owner, "t", bad); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("missing member err = %v", err)
	}

	renamed, err := svc.RenameMember(ctx, owner, "t", member.ID, "爱人")
	if err != nil || renamed.Name != "爱人" {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}
	if _, err := svc.RenameMember(ctx, owner, "t", 9999, "x"); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("rename missing err = %v", err)
	}
	if err := svc.DeleteMember(ctx, owner, "t", member.ID); err != nil {
		t.Fatalf("delete member: %v", err)
	}
	if err := svc.DeleteMember(ctx, owner, "t", member.ID); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("delete missing member err = %v", err)
	}
}

func TestMemberVisibilityUpdate(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)

	// 新增时即可标记为不在记账中显示。
	hidden, err := svc.CreateMemberVisible(ctx, owner, "t", "配偶", false)
	if err != nil || hidden.Visible {
		t.Fatalf("hidden member = %+v, %v", hidden, err)
	}
	list, err := svc.ListMembers(ctx, owner)
	if err != nil || len(list) != 1 || list[0].Visible || list[0].Name != "配偶" {
		t.Fatalf("members = %+v, %v", list, err)
	}

	// 只切换显示状态：昵称需解密回填，且可再切回显示。
	show := true
	updated, err := svc.UpdateMember(ctx, owner, "t", hidden.ID, MemberInput{Visible: &show})
	if err != nil || !updated.Visible || updated.Name != "配偶" {
		t.Fatalf("toggle visible = %+v, %v", updated, err)
	}

	// 同时改名与隐藏。
	hide := false
	name := "爱人"
	both, err := svc.UpdateMember(ctx, owner, "t", hidden.ID, MemberInput{Name: &name, Visible: &hide})
	if err != nil || both.Visible || both.Name != "爱人" {
		t.Fatalf("rename+hide = %+v, %v", both, err)
	}

	// 入参与目标校验。
	if _, err := svc.UpdateMember(ctx, owner, "t", hidden.ID, MemberInput{}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("empty input err = %v", err)
	}
	blank := "  "
	if _, err := svc.UpdateMember(ctx, owner, "t", hidden.ID, MemberInput{Name: &blank}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("blank name err = %v", err)
	}
	if _, err := svc.UpdateMember(ctx, owner, "t", 9999, MemberInput{Visible: &show}); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("missing member err = %v", err)
	}
}

func TestSummaryFilteredByMember(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)

	spouse, err := svc.CreateMember(ctx, owner, "t", "配偶")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}
	child, err := svc.CreateMember(ctx, owner, "t", "子女")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}

	// 无成员归属的条目不应出现在任何成员视图里。
	if _, err := svc.CreateItem(ctx, owner, "t", validInput()); err != nil {
		t.Fatalf("create unmembered item: %v", err)
	}
	spouseIn := validInput()
	spouseIn.MemberID = &spouse.ID
	if _, err := svc.CreateItem(ctx, owner, "t", spouseIn); err != nil {
		t.Fatalf("create spouse item: %v", err)
	}
	childIn := validInput()
	childIn.Category = domain.LedgerCategoryLiability
	childIn.SubType = "mortgage"
	childIn.MemberID = &child.ID
	if _, err := svc.CreateItem(ctx, owner, "t", childIn); err != nil {
		t.Fatalf("create child item: %v", err)
	}

	all, err := svc.Summary(ctx, owner, nil)
	if err != nil || all.ItemCount != 3 {
		t.Fatalf("all summary = %+v, %v", all, err)
	}
	// nil 表示不过滤，聚合口径与过滤前一致。
	if all.TotalAssetCents != 2*spouseIn.AmountCents || all.TotalLiabilityCents != childIn.AmountCents {
		t.Fatalf("all totals = %+v", all)
	}

	onlySpouse, err := svc.Summary(ctx, owner, &spouse.ID)
	if err != nil || onlySpouse.ItemCount != 1 {
		t.Fatalf("spouse summary = %+v, %v", onlySpouse, err)
	}
	if onlySpouse.TotalAssetCents != spouseIn.AmountCents || onlySpouse.TotalLiabilityCents != 0 {
		t.Fatalf("spouse totals = %+v", onlySpouse)
	}
	// 分类骨架保持完整，未命中的分类金额为零。
	if len(onlySpouse.Groups) != len(domain.LedgerCategories()) {
		t.Fatalf("spouse groups = %d", len(onlySpouse.Groups))
	}

	onlyChild, err := svc.Summary(ctx, owner, &child.ID)
	if err != nil || onlyChild.ItemCount != 1 || onlyChild.TotalLiabilityCents != childIn.AmountCents {
		t.Fatalf("child summary = %+v, %v", onlyChild, err)
	}

	missing := uint64(9999)
	none, err := svc.Summary(ctx, owner, &missing)
	if err != nil || none.ItemCount != 0 || none.NetAssetCents != 0 || len(none.Groups) != len(domain.LedgerCategories()) {
		t.Fatalf("missing member summary = %+v, %v", none, err)
	}

	// 「我」= 未归属任何成员的条目。
	self, err := svc.SummaryScoped(ctx, owner, nil, true)
	if err != nil || self.ItemCount != 1 || self.TotalAssetCents != validInput().AmountCents {
		t.Fatalf("self summary = %+v, %v", self, err)
	}

	// 删除成员不改写条目上的 member_id（行 MAC 保护），历史归属仍可查询。
	if err := svc.DeleteMember(ctx, owner, "t", spouse.ID); err != nil {
		t.Fatalf("delete member: %v", err)
	}
	if after, err := svc.Summary(ctx, owner, &spouse.ID); err != nil || after.ItemCount != 1 {
		t.Fatalf("deleted member summary = %+v, %v", after, err)
	}
}

func TestMemberLimit(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	for i := 0; i < MaxMembers; i++ {
		if _, err := svc.CreateMember(ctx, owner, "t", "成员"); err != nil {
			t.Fatalf("create member %d: %v", i, err)
		}
	}
	if _, err := svc.CreateMember(ctx, owner, "t", "超出"); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("member limit err = %v", err)
	}
}

func TestExportAndDeletion(t *testing.T) {
	svc, repo := newService(t)
	ctx, owner := consented(t, svc)
	if _, err := svc.CreateItem(ctx, owner, "t", validInput()); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := svc.CreateMember(ctx, owner, "t", "我"); err != nil {
		t.Fatalf("member: %v", err)
	}

	raw, filename, err := svc.Export(ctx, owner, "t", testExportPassphrase)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if !security.IsEncryptedExport(raw) || strings.Contains(string(raw), "招商银行活期") {
		t.Fatalf("export must be an encrypted envelope without plaintext")
	}
	plain, err := security.OpenExportEnvelope(testExportPassphrase, raw)
	if err != nil {
		t.Fatalf("open envelope: %v", err)
	}
	if !strings.Contains(string(plain), "招商银行活期") || !strings.Contains(filename, "家庭资产账本") {
		t.Fatalf("export payload/filename unexpected: %s / %s", filename, plain[:min(len(plain), 80)])
	}
	// 导出写入审计。
	logs, _ := repo.ListAuditLogs(ctx, owner)
	found := false
	for _, l := range logs {
		if l.Action == "privacy.export" {
			found = true
		}
	}
	if !found {
		t.Fatal("export audit missing")
	}

	status, err := svc.DeletionStatus(ctx, owner)
	if err != nil || status.Status != "none" {
		t.Fatalf("deletion status = %+v, %v", status, err)
	}
	requested, err := svc.RequestDeletion(ctx, owner, "t")
	if err != nil || requested.Status != domain.LedgerDeletionPending || requested.DaysLeft != 7 {
		t.Fatalf("request deletion = %+v, %v", requested, err)
	}
	status, _ = svc.DeletionStatus(ctx, owner)
	if status.Status != domain.LedgerDeletionPending {
		t.Fatalf("status = %+v", status)
	}
	cancelled, err := svc.CancelDeletion(ctx, owner, "t")
	if err != nil || cancelled.Status != domain.LedgerDeletionCancelled {
		t.Fatalf("cancel = %+v, %v", cancelled, err)
	}
	// 已撤销后再次撤销是幂等的。
	if again, err := svc.CancelDeletion(ctx, owner, "t"); err != nil || again.Status != "none" {
		t.Fatalf("cancel again = %+v, %v", again, err)
	}
}

func TestPurgeNowAndDue(t *testing.T) {
	svc, repo := newService(t)
	ctx, owner := consented(t, svc)
	if _, err := svc.CreateItem(ctx, owner, "t", validInput()); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := svc.PurgeNow(ctx, owner, "t"); err != nil {
		t.Fatalf("purge now: %v", err)
	}
	if keyring, err := repo.GetKeyring(ctx, owner); err != nil || keyring != nil {
		t.Fatalf("keyring should be removed: %+v, %v", keyring, err)
	}

	// 到期清扫：直接写入一条已到期申请。
	other := svc.OwnerRef(99)
	if _, err := svc.AcceptConsent(ctx, other, domain.LedgerConsentPolicyVersion, "ip", "t"); err != nil {
		t.Fatalf("consent other: %v", err)
	}
	now := time.Now().UTC()
	if err := repo.UpsertDeletion(ctx, &domain.LedgerDeletionRequest{
		OwnerRef: other, Status: domain.LedgerDeletionPending,
		RequestedAt: now.AddDate(0, 0, -40), ExecuteAfter: now.Add(-time.Hour), UpdatedAt: now,
	}); err != nil {
		t.Fatalf("upsert deletion: %v", err)
	}
	purged, err := svc.PurgeDue(ctx)
	if err != nil || purged != 1 {
		t.Fatalf("purge due = %d, %v", purged, err)
	}
}

func TestLoadItemsEmpty(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	items, err := svc.loadItems(ctx, svc.repo, owner)
	if err != nil || len(items) != 0 {
		t.Fatalf("empty load = %d, %v", len(items), err)
	}
	summary, err := svc.Summary(ctx, owner, nil)
	if err != nil || summary.ItemCount != 0 || len(summary.Groups) != 5 {
		t.Fatalf("empty summary = %+v, %v", summary, err)
	}
}

func TestMacTamperDetected(t *testing.T) {
	svc, repo := newService(t)
	ctx, owner := consented(t, svc)
	created, err := svc.CreateItem(ctx, owner, "t", validInput())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	// 直接改写密文列，模拟数据库层静默篡改。
	if err := repo.Transaction(ctx, func(tx *repository.Repository) error {
		row, err := tx.GetItem(ctx, owner, created.ID)
		if err != nil {
			return err
		}
		row.AmtCipher = append([]byte(nil), row.AmtCipher...)
		row.AmtCipher[len(row.AmtCipher)-1] ^= 0xff
		_, err = tx.UpdateItem(ctx, row, row.Version)
		return err
	}); err != nil {
		t.Fatalf("tamper: %v", err)
	}
	if _, err := svc.ListItems(ctx, owner, ItemFilter{}); bizerr.CodeOf(err) != bizerr.CodeInternal {
		t.Fatalf("tampered read err = %v, want internal", err)
	}
}

func TestNewDefaultsAndNormalization(t *testing.T) {
	_, repo := newService(t)
	keys, err := security.LoadKeys(security.KeyConfig{AllowDev: true})
	if err != nil {
		t.Fatalf("keys: %v", err)
	}
	svc := New(repo, keys, Options{})
	if svc.opts.MaxItems != 2000 || svc.opts.DeletionGraceDays != domain.LedgerDeletionGraceDays {
		t.Fatalf("defaults = %+v", svc.opts)
	}
	if svc.ReauthWindow() != 5*time.Minute {
		t.Fatalf("reauth window = %v", svc.ReauthWindow())
	}

	ctx, owner := consented(t, svc)
	// 省略子类/币种/资产类型时应归一化为默认值。
	item, err := svc.CreateItem(ctx, owner, "t", ItemInput{Name: "现金", Category: domain.LedgerCategoryLiquid, AmountCents: 100})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if item.SubType != "bank_current" || item.Currency != domain.LedgerCurrencyCNY || item.RiskType != domain.LedgerRiskNone {
		t.Fatalf("normalized = %+v", item)
	}
}

func TestDirectIdentifierPatterns(t *testing.T) {
	cases := map[string]string{
		"110101199003072316":  "疑似身份证号",
		"6222021234567890123": "疑似银行卡号",
		"13800001111":         "疑似手机号",
	}
	for input, want := range cases {
		if got := containsDirectIdentifier("备注 " + input); got != want {
			t.Fatalf("containsDirectIdentifier(%q) = %q, want %q", input, got, want)
		}
	}
	if containsDirectIdentifier("招商银行活期 22 万") != "" {
		t.Fatal("normal text should not be flagged")
	}
}

func TestMemberMacTamperDetected(t *testing.T) {
	svc, repo := newService(t)
	ctx, owner := consented(t, svc)
	member, err := svc.CreateMember(ctx, owner, "t", "配偶")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}
	if err := repo.Transaction(ctx, func(tx *repository.Repository) error {
		row, err := tx.GetMember(ctx, owner, member.ID)
		if err != nil {
			return err
		}
		row.NameCipher = append([]byte(nil), row.NameCipher...)
		row.NameCipher[len(row.NameCipher)-1] ^= 0xff
		return tx.UpdateMember(ctx, row)
	}); err != nil {
		t.Fatalf("tamper: %v", err)
	}
	if _, err := svc.ListMembers(ctx, owner); bizerr.CodeOf(err) != bizerr.CodeInternal {
		t.Fatalf("tampered member read err = %v", err)
	}
}

func TestSortItemsStableOnEqualTime(t *testing.T) {
	fixed := time.Unix(1_700_000_000, 0).UTC()
	items := []ItemView{
		{ID: 1, UpdatedAt: fixed},
		{ID: 3, UpdatedAt: fixed},
		{ID: 2, UpdatedAt: fixed.Add(time.Minute)},
	}
	sortItems(items)
	if items[0].ID != 2 || items[1].ID != 3 || items[2].ID != 1 {
		t.Fatalf("sort order = %d,%d,%d", items[0].ID, items[1].ID, items[2].ID)
	}
}

func TestExportWithoutConsent(t *testing.T) {
	svc, _ := newService(t)
	if _, _, err := svc.Export(context.Background(), svc.OwnerRef(77), "t", testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeForbidden {
		t.Fatalf("export without consent err = %v", err)
	}
}

func TestUpdateWithoutVersionSkipsConflict(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	created, err := svc.CreateItem(ctx, owner, "t", validInput())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	in := validInput()
	in.AmountCents = 9_900_000
	updated, err := svc.UpdateItem(ctx, owner, "t", created.ID, UpdateInput{ItemInput: in})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.AmountCents != in.AmountCents || updated.Version != created.Version+1 {
		t.Fatalf("updated = %+v", updated)
	}
}

func TestItemUpdatedAtSupportsDefaultCurrentAndHistoricalDates(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	fixedNow := time.Date(2026, 12, 17, 10, 0, 0, 0, ledgerZone)
	svc.now = func() time.Time { return fixedNow }
	dateInLedgerZone := func(at time.Time) string { return at.In(ledgerZone).Format(ledgerDateLayout) }

	// 缺省更新时间取当前时刻。
	in := validInput()
	created, err := svc.CreateItem(ctx, owner, "t", in)
	if err != nil {
		t.Fatalf("create default: %v", err)
	}
	if !created.UpdatedAt.Equal(security.RowTime(fixedNow)) {
		t.Fatalf("default updated_at = %v, want %v", created.UpdatedAt, security.RowTime(fixedNow))
	}

	// 新增可回填历史日期，读取仍需通过行 MAC 校验。
	in.UpdatedAt = "2025-03-01"
	historical, err := svc.CreateItem(ctx, owner, "t", in)
	if err != nil {
		t.Fatalf("create historical: %v", err)
	}
	if got := dateInLedgerZone(historical.UpdatedAt); got != "2025-03-01" {
		t.Fatalf("historical updated_at = %s, want 2025-03-01", got)
	}
	list, err := svc.ListItems(ctx, owner, ItemFilter{Limit: 20})
	if err != nil || list.Total != 2 {
		t.Fatalf("list after historical create = %+v, %v", list, err)
	}

	// 编辑可改为其他历史日期，也可显式选择当天。
	in.UpdatedAt = "2024-06-15"
	in.AmountCents = historical.AmountCents + 100
	updated, err := svc.UpdateItem(ctx, owner, "t", historical.ID, UpdateInput{ItemInput: in, Version: 1})
	if err != nil {
		t.Fatalf("update historical: %v", err)
	}
	if got := dateInLedgerZone(updated.UpdatedAt); got != "2024-06-15" {
		t.Fatalf("updated historical updated_at = %s, want 2024-06-15", got)
	}
	if _, err := svc.ListItems(ctx, owner, ItemFilter{Limit: 20}); err != nil {
		t.Fatalf("list after historical update: %v", err)
	}

	in.UpdatedAt = "2026-12-17"
	updated, err = svc.UpdateItem(ctx, owner, "t", historical.ID, UpdateInput{ItemInput: in, Version: 2})
	if err != nil {
		t.Fatalf("update today: %v", err)
	}
	if !updated.UpdatedAt.Equal(security.RowTime(fixedNow)) {
		t.Fatalf("today updated_at = %v, want %v", updated.UpdatedAt, security.RowTime(fixedNow))
	}

	// 非法格式、未来日期与过早日期均拒绝。
	for _, raw := range []string{"2025/03/01", "2026-12-18", "1999-12-31"} {
		bad := validInput()
		bad.UpdatedAt = raw
		if _, err := svc.CreateItem(ctx, owner, "t", bad); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("updated_at %q err = %v, want invalid argument", raw, err)
		}
		if _, err := svc.UpdateItem(ctx, owner, "t", historical.ID, UpdateInput{ItemInput: bad, Version: 3}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("update updated_at %q err = %v, want invalid argument", raw, err)
		}
	}
}

// TestPrivacyRateLimit 导出/导入按 owner 滑动窗口限流：包含失败尝试、
// 跨 owner 独立计数、时间窗口滚动后恢复。
func TestPrivacyRateLimit(t *testing.T) {
	svc, _ := newService(t)
	svc.opts.ExportRatePerMinute = 2
	svc.opts.ImportRatePerMinute = 1
	svc.exportOps = map[string][]time.Time{}
	svc.importOps = map[string][]time.Time{}
	base := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return base }
	owner := svc.OwnerRef(42)

	if err := svc.allowPrivacyOp(privacyOpExport, owner); err != nil {
		t.Fatalf("first export: %v", err)
	}
	if err := svc.allowPrivacyOp(privacyOpExport, owner); err != nil {
		t.Fatalf("second export: %v", err)
	}
	if err := svc.allowPrivacyOp(privacyOpExport, owner); bizerr.CodeOf(err) != bizerr.CodeRateLimited {
		t.Fatalf("third export err = %v, want rate limited", err)
	}

	// 时间推进 1 分钟后窗口滚动，恢复可用。
	base = base.Add(time.Minute)
	if err := svc.allowPrivacyOp(privacyOpExport, owner); err != nil {
		t.Fatalf("export after window: %v", err)
	}

	// 不同 owner 独立计数。
	if err := svc.allowPrivacyOp(privacyOpExport, svc.OwnerRef(43)); err != nil {
		t.Fatalf("other owner export: %v", err)
	}

	// 导入桶独立于导出桶。
	if err := svc.allowPrivacyOp(privacyOpImport, owner); err != nil {
		t.Fatalf("first import: %v", err)
	}
	if err := svc.allowPrivacyOp(privacyOpImport, owner); bizerr.CodeOf(err) != bizerr.CodeRateLimited {
		t.Fatalf("second import err = %v, want rate limited", err)
	}
}
