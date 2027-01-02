package service

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"peak/libs/domain"
	bizerr "peak/libs/errors"
	"peak/libs/security"
)

// decryptedExport 解出导出信封的明文载荷，供测试编辑后按历史明文形态重新导入。
func decryptedExport(t *testing.T, raw []byte) []byte {
	t.Helper()
	plain, err := security.OpenExportEnvelope(testExportPassphrase, raw)
	if err != nil {
		t.Fatalf("open envelope: %v", err)
	}
	return plain
}

func seedFullLedger(t *testing.T, svc *Service, ctx context.Context, owner string) (*ItemView, *MemberView, *CashflowItemView, *CashflowEntryView) {
	t.Helper()
	member, err := svc.CreateMember(ctx, owner, "t", "配偶")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}
	item, err := svc.CreateItem(ctx, owner, "t", ItemInput{
		Name: "招商银行活期", Category: domain.LedgerCategoryLiquid, SubType: "bank_current",
		AmountCents: 2_200_000, Currency: domain.LedgerCurrencyCNY, RiskType: domain.LedgerRiskCash,
		MemberID: &member.ID, Note: "工资卡",
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}
	if _, err := svc.UpsertValuation(ctx, owner, "t", ValuationInput{
		ValueDate: "2026-03-01", ValueCents: 1_500_000, Reason: domain.LedgerAdjustOtherReason,
	}); err != nil {
		t.Fatalf("create valuation: %v", err)
	}
	if _, err := svc.CreateCashFlow(ctx, owner, "t", CashFlowInput{
		FlowDate: "2026-03-02", Direction: domain.LedgerFlowIn, AmountCents: 800_000,
		Note: "追加投入", MemberID: &member.ID,
	}); err != nil {
		t.Fatalf("create cashflow: %v", err)
	}
	flowItem := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Year: "2026", Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Name: "工资", AmountCents: 2_000_000, Frequency: domain.CashflowFrequencyMonthly,
	})
	entry, err := svc.CreateCashflowEntry(ctx, owner, "t", flowItem.ID, CashflowEntryInput{
		Month: "2026-03", AmountCents: 2_000_000, Note: "三月工资",
	})
	if err != nil {
		t.Fatalf("create cashflow entry: %v", err)
	}
	return item, member, flowItem, entry
}

func TestImportReplaceRoundTripAndSnapshots(t *testing.T) {
	svc, repo := newService(t)
	fixedCashflowNow(svc, "2026-01-15 12:00")
	ctx, owner := consented(t, svc)
	member, err := svc.CreateMember(ctx, owner, "t", "配偶")
	if err != nil {
		t.Fatalf("member: %v", err)
	}
	if _, err := svc.CreateItem(ctx, owner, "t", ItemInput{
		Name: "招商银行活期", Category: domain.LedgerCategoryLiquid, SubType: "bank_current",
		AmountCents: 2_200_000, Currency: domain.LedgerCurrencyCNY, RiskType: domain.LedgerRiskCash,
		MemberID: &member.ID, Note: "工资卡",
	}); err != nil {
		t.Fatalf("create item 1: %v", err)
	}
	fixedCashflowNow(svc, "2026-03-15 12:00")
	if _, err := svc.CreateItem(ctx, owner, "t", ItemInput{
		Name: "自住房", Category: domain.LedgerCategoryFixed, SubType: "house_self",
		AmountCents: 500_000, Currency: domain.LedgerCurrencyCNY, RiskType: domain.LedgerRiskFixed,
	}); err != nil {
		t.Fatalf("create item 2: %v", err)
	}
	if _, err := svc.UpsertValuation(ctx, owner, "t", ValuationInput{
		ValueDate: "2026-03-01", ValueCents: 1_500_000, Reason: domain.LedgerAdjustOtherReason,
	}); err != nil {
		t.Fatalf("valuation: %v", err)
	}
	if _, err := svc.CreateCashFlow(ctx, owner, "t", CashFlowInput{
		FlowDate: "2026-03-02", Direction: domain.LedgerFlowIn, AmountCents: 800_000,
		Note: "追加投入", MemberID: &member.ID,
	}); err != nil {
		t.Fatalf("cash flow: %v", err)
	}
	flowItem := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Year: "2026", Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Name: "工资", AmountCents: 2_000_000, Frequency: domain.CashflowFrequencyMonthly,
	})
	if _, err := svc.CreateCashflowEntry(ctx, owner, "t", flowItem.ID, CashflowEntryInput{
		Month: "2026-03", AmountCents: 2_000_000, Note: "三月工资",
	}); err != nil {
		t.Fatalf("entry: %v", err)
	}
	raw, _, err := svc.Export(ctx, owner, "t", testExportPassphrase)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	raw = decryptedExport(t, raw)

	// 篡改导出文件中的当月快照：导入后应以条目重算结果为准。
	var payload ExportPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	for i := range payload.Snapshots {
		if payload.Snapshots[i].Period == "2026-03" {
			payload.Snapshots[i].Payload.TotalAssetCents = 9_999_999
			payload.Snapshots[i].Payload.NetAssetCents = 9_999_999
			payload.Snapshots[i].Payload.TotalLiabilityCents = 0
		}
	}
	importRaw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	// 覆盖前新增一条多余资产与多余成员，验证覆盖模式会清空旧数据。
	if _, err := svc.CreateItem(ctx, owner, "t", validInput()); err != nil {
		t.Fatalf("extra item: %v", err)
	}
	if _, err := svc.CreateMember(ctx, owner, "t", "多余成员"); err != nil {
		t.Fatalf("extra member: %v", err)
	}

	result, err := svc.Import(ctx, owner, "t", importRaw, ImportModeReplace, testExportPassphrase)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if result.Mode != ImportModeReplace || result.Items != 2 || result.Members != 1 ||
		result.Snapshots != 2 || result.Valuations != 1 || result.CashFlows != 1 ||
		result.CashflowItems != 1 || result.CashflowEntries != 1 {
		t.Fatalf("result = %+v", result)
	}

	items, err := svc.ListItems(ctx, owner, ItemFilter{})
	if err != nil {
		t.Fatalf("list items: %v", err)
	}
	byName := map[string]ItemView{}
	manualCount := 0
	for _, it := range items.Items {
		byName[it.Name] = it
		if !it.ReadOnly {
			manualCount++
		}
	}
	if manualCount != 2 || items.Total != 3 {
		t.Fatalf("items total = %d, manual = %d", items.Total, manualCount)
	}
	account, ok := byName["招商银行活期"]
	if !ok || account.AmountCents != 2_200_000 || account.Note != "工资卡" || account.MemberName != "配偶" {
		t.Fatalf("restored account item = %+v", account)
	}
	house, ok := byName["自住房"]
	if !ok || house.AmountCents != 500_000 || house.MemberID != nil {
		t.Fatalf("restored house item = %+v", house)
	}
	cashRow, ok := byName["账户现金"]
	if !ok || !cashRow.ReadOnly || cashRow.Category != domain.LedgerCategoryInvestment || cashRow.AmountCents != 800_000 {
		t.Fatalf("auto cash item = %+v", cashRow)
	}
	members, err := svc.ListMembers(ctx, owner)
	if err != nil || len(members) != 1 || members[0].Name != "配偶" || !members[0].Visible {
		t.Fatalf("restored members = %+v, %v", members, err)
	}
	if account.MemberID == nil || *account.MemberID != members[0].ID {
		t.Fatalf("member mapping failed: item=%+v member=%+v", account.MemberID, members[0])
	}

	valuations, err := svc.ListValuations(ctx, owner)
	if err != nil || len(valuations) != 1 || valuations[0].ValueDate != "2026-03-01" || valuations[0].ValueCents != 1_500_000 {
		t.Fatalf("valuations = %+v, %v", valuations, err)
	}
	cashFlows, err := svc.ListCashFlows(ctx, owner)
	if err != nil || len(cashFlows) != 1 || cashFlows[0].AmountCents != 800_000 || cashFlows[0].Note != "追加投入" {
		t.Fatalf("cash flows = %+v, %v", cashFlows, err)
	}
	if cashFlows[0].MemberID == nil || *cashFlows[0].MemberID != members[0].ID || cashFlows[0].MemberName != "配偶" {
		t.Fatalf("cash flow member = %+v", cashFlows[0])
	}

	flowItems, err := svc.loadCashflowItems(ctx, svc.repo, owner)
	if err != nil || len(flowItems) != 1 || flowItems[0].Name != "工资" || flowItems[0].AmountCents != 2_000_000 {
		t.Fatalf("flow items = %+v, %v", flowItems, err)
	}
	entries, err := svc.loadAllCashflowEntries(ctx, svc.repo, owner)
	if err != nil || len(entries) != 1 || entries[0].AmountCents != 2_000_000 || entries[0].Note != "三月工资" {
		t.Fatalf("flow entries = %+v, %v", entries, err)
	}
	if entries[0].ItemID != flowItems[0].ID {
		t.Fatalf("entry item mapping = %d, want %d", entries[0].ItemID, flowItems[0].ID)
	}

	snaps, err := svc.Snapshots(ctx, owner, "2026")
	if err != nil || len(snaps) != 2 {
		t.Fatalf("snapshots = %+v, %v", snaps, err)
	}
	snapByPeriod := map[string]SnapshotView{}
	for _, snap := range snaps {
		snapByPeriod[snap.Period] = snap
	}
	if got := snapByPeriod["2026-01"].Payload.TotalAssetCents; got != 2_200_000 {
		t.Fatalf("historical snapshot total = %d, want 2200000", got)
	}
	if got := snapByPeriod["2026-03"].Payload.TotalAssetCents; got != 3_500_000 {
		t.Fatalf("current snapshot total = %d, want 3500000", got)
	}

	logs, err := repo.ListAuditLogs(ctx, owner)
	if err != nil {
		t.Fatalf("audit logs: %v", err)
	}
	importedAudit := false
	for _, log := range logs {
		if log.Action == "privacy.import" {
			importedAudit = true
		}
	}
	if !importedAudit {
		t.Fatal("privacy.import audit missing")
	}
}

func TestImportMergeAndDanglingMember(t *testing.T) {
	svc, _ := newService(t)
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx := context.Background()
	owner1 := svc.OwnerRef(11)
	owner2 := svc.OwnerRef(12)
	for _, owner := range []string{owner1, owner2} {
		if _, err := svc.AcceptConsent(ctx, owner, domain.LedgerConsentPolicyVersion, "ip", "t"); err != nil {
			t.Fatalf("consent: %v", err)
		}
	}
	if _, err := svc.CreateItem(ctx, owner1, "t", func() ItemInput {
		in := validInput()
		in.Name = "原有资产"
		return in
	}()); err != nil {
		t.Fatalf("owner1 item: %v", err)
	}
	seedFullLedger(t, svc, ctx, owner2)
	raw, _, err := svc.Export(ctx, owner2, "t", testExportPassphrase)
	if err != nil {
		t.Fatalf("export owner2: %v", err)
	}
	raw = decryptedExport(t, raw)

	result, err := svc.Import(ctx, owner1, "t", raw, ImportModeMerge, testExportPassphrase)
	if err != nil {
		t.Fatalf("merge import: %v", err)
	}
	if result.Mode != ImportModeMerge || result.Items != 1 || result.Members != 1 ||
		result.Valuations != 1 || result.CashFlows != 1 || result.CashflowItems != 1 || result.CashflowEntries != 1 {
		t.Fatalf("merge result = %+v", result)
	}
	items, err := svc.ListItems(ctx, owner1, ItemFilter{})
	if err != nil || items.Total != 3 {
		t.Fatalf("merged items = %+v, %v", items, err)
	}
	members, err := svc.ListMembers(ctx, owner1)
	if err != nil || len(members) != 1 || members[0].Name != "配偶" {
		t.Fatalf("merged members = %+v, %v", members, err)
	}
	var imported *ItemView
	for i := range items.Items {
		if items.Items[i].Name == "招商银行活期" {
			imported = &items.Items[i]
		}
	}
	if imported == nil || imported.MemberID == nil || *imported.MemberID != members[0].ID || imported.MemberName != "配偶" {
		t.Fatalf("merged imported item = %+v", imported)
	}

	// 覆盖导入带有悬空成员引用（成员已删除但条目保留快照）的导出文件。
	var payload ExportPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	danglingID := uint64(9999)
	payload.Items = append(payload.Items, ItemView{
		ID: 77, Name: "历史资产", Category: domain.LedgerCategoryLiquid, SubType: "bank_current",
		AmountCents: 100_000, Currency: domain.LedgerCurrencyCNY, RiskType: domain.LedgerRiskNone,
		MemberID: &danglingID, MemberName: "已删除成员", Note: "",
	})
	for i := range payload.Snapshots {
		for j := range payload.Snapshots[i].Payload.Breakdown {
			payload.Snapshots[i].Payload.Breakdown[j].Label = ""
		}
	}
	edited, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if _, err := svc.Import(ctx, owner1, "t", edited, ImportModeReplace, testExportPassphrase); err != nil {
		t.Fatalf("replace import: %v", err)
	}
	items, err = svc.ListItems(ctx, owner1, ItemFilter{})
	if err != nil || items.Total != 3 {
		t.Fatalf("replaced items = %+v, %v", items, err)
	}
	var dangling *ItemView
	for i := range items.Items {
		if items.Items[i].Name == "历史资产" {
			dangling = &items.Items[i]
		}
	}
	if dangling == nil || dangling.MemberID != nil || dangling.MemberName != "已删除成员" {
		t.Fatalf("dangling item = %+v", dangling)
	}
	snaps, err := svc.Snapshots(ctx, owner1, "2026")
	if err != nil || len(snaps) == 0 || len(snaps[0].Payload.Breakdown) == 0 ||
		snaps[0].Payload.Breakdown[0].Label == "" {
		t.Fatalf("snapshot label fallback = %+v, %v", snaps, err)
	}

	// 追加模式下叠加现有数量后超过条目上限应拒绝且不破坏现有数据。
	if _, err := svc.CreateItem(ctx, owner1, "t", validInput()); err != nil {
		t.Fatalf("third item: %v", err)
	}
	if _, err := svc.Import(ctx, owner1, "t", raw, ImportModeMerge, testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("merge over item limit err = %v", err)
	}
	items, err = svc.ListItems(ctx, owner1, ItemFilter{})
	if err != nil || items.Total != 4 {
		t.Fatalf("items after rejected merge = %+v, %v", items, err)
	}
}

func TestImportValidationCases(t *testing.T) {
	svc, _ := newService(t)
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx, owner := consented(t, svc)
	seedFullLedger(t, svc, ctx, owner)
	raw, _, err := svc.Export(ctx, owner, "t", testExportPassphrase)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	raw = decryptedExport(t, raw)

	// 未同意处理告知的用户不能导入。
	other := svc.OwnerRef(50)
	if _, err := svc.Import(ctx, other, "t", raw, ImportModeReplace, testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeForbidden {
		t.Fatalf("import without consent err = %v", err)
	}
	if _, err := svc.Import(ctx, owner, "t", raw, "weird", testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("bad mode err = %v", err)
	}
	if _, err := svc.Import(ctx, owner, "t", []byte("  "), ImportModeReplace, testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("empty body err = %v", err)
	}
	if _, err := svc.Import(ctx, owner, "t", []byte("{"), ImportModeReplace, testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("bad json err = %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*ExportPayload)
	}{
		{"missing exported_at", func(p *ExportPayload) { p.ExportedAt = time.Time{} }},
		{"member zero id", func(p *ExportPayload) { p.Members[0].ID = 0 }},
		{"member duplicate id", func(p *ExportPayload) { p.Members = append(p.Members, p.Members[0]) }},
		{"member empty name", func(p *ExportPayload) { p.Members[0].Name = "  " }},
		{"member long name", func(p *ExportPayload) { p.Members[0].Name = strings.Repeat("名", MaxMemberNameLen+1) }},
		{"member identifier", func(p *ExportPayload) { p.Members[0].Name = "110101199003072316" }},
		{"member negative sort", func(p *ExportPayload) { p.Members[0].SortOrder = -1 }},
		{"item zero amount", func(p *ExportPayload) { p.Items[0].AmountCents = 0 }},
		{"item identifier name", func(p *ExportPayload) { p.Items[0].Name = "手机 13800001111" }},
		{"item member identifier", func(p *ExportPayload) { p.Items[0].MemberName = "13800001111" }},
		{"valuation empty date", func(p *ExportPayload) { p.Valuations[0].ValueDate = "" }},
		{"valuation bad date", func(p *ExportPayload) { p.Valuations[0].ValueDate = "2026-02-30" }},
		{"valuation zero amount", func(p *ExportPayload) { p.Valuations[0].ValueCents = 0 }},
		{"valuation bad reason", func(p *ExportPayload) { p.Valuations[0].Reason = "guess" }},
		{"cashflow empty date", func(p *ExportPayload) { p.CashFlows[0].FlowDate = "" }},
		{"cashflow bad direction", func(p *ExportPayload) { p.CashFlows[0].Direction = "sideways" }},
		{"cashflow zero amount", func(p *ExportPayload) { p.CashFlows[0].AmountCents = 0 }},
		{"cashflow long note", func(p *ExportPayload) { p.CashFlows[0].Note = strings.Repeat("好", MaxReturnNoteLen+1) }},
		{"cashflow identifier note", func(p *ExportPayload) { p.CashFlows[0].Note = "6222021234567890123" }},
		{"cashflow member identifier", func(p *ExportPayload) { p.CashFlows[0].MemberName = "13800001111" }},
		{"cf item zero id", func(p *ExportPayload) { p.CashflowItems[0].ID = 0 }},
		{"cf item duplicate id", func(p *ExportPayload) { p.CashflowItems = append(p.CashflowItems, p.CashflowItems[0]) }},
		{"cf item negative sort", func(p *ExportPayload) { p.CashflowItems[0].SortOrder = -1 }},
		{"cf item invalid fields", func(p *ExportPayload) { p.CashflowItems[0].Direction = "weird" }},
		{"cf entry unknown item", func(p *ExportPayload) { p.CashflowEntries[0].ItemID = 9999 }},
		{"cf entry bad month", func(p *ExportPayload) { p.CashflowEntries[0].Month = "2026/03" }},
		{"cf entry year mismatch", func(p *ExportPayload) { p.CashflowEntries[0].Month = "2025-03" }},
		{"cf entry direction mismatch", func(p *ExportPayload) { p.CashflowEntries[0].Direction = "expense" }},
		{"cf entry zero amount", func(p *ExportPayload) { p.CashflowEntries[0].AmountCents = 0 }},
		{"cf entry identifier note", func(p *ExportPayload) { p.CashflowEntries[0].Note = "13800001111" }},
		{"snapshot bad period", func(p *ExportPayload) { p.Snapshots[0].Period = "2026-3" }},
		{"snapshot future period", func(p *ExportPayload) { p.Snapshots[0].Period = "2099-01" }},
		{"snapshot duplicate period", func(p *ExportPayload) { p.Snapshots = append(p.Snapshots, p.Snapshots[0]) }},
		{"snapshot negative total", func(p *ExportPayload) {
			p.Snapshots[0].Payload.TotalAssetCents = -1
			p.Snapshots[0].Payload.NetAssetCents = -1
		}},
		{"snapshot net mismatch", func(p *ExportPayload) { p.Snapshots[0].Payload.NetAssetCents++ }},
		{"snapshot bad breakdown category", func(p *ExportPayload) {
			p.Snapshots[0].Payload.Breakdown = append(p.Snapshots[0].Payload.Breakdown, SnapshotBreakdown{
				Category: "weird", Label: "x", AmountCents: 1, Count: 1,
			})
		}},
		{"snapshot negative breakdown", func(p *ExportPayload) { p.Snapshots[0].Payload.Breakdown[0].AmountCents = -1 }},
		{"too many items", func(p *ExportPayload) {
			for len(p.Items) <= svc.opts.MaxItems {
				copyItem := p.Items[0]
				copyItem.Name = "额外资产"
				p.Items = append(p.Items, copyItem)
			}
		}},
		{"too many members", func(p *ExportPayload) {
			for i := 0; len(p.Members) <= MaxMembers; i++ {
				p.Members = append(p.Members, MemberView{
					ID: uint64(100 + i), Name: "成员", SortOrder: i, Visible: true,
				})
			}
		}},
		{"too many cashflow items", func(p *ExportPayload) {
			for i := 0; len(p.CashflowItems) <= MaxCashflowItems; i++ {
				copyItem := p.CashflowItems[0]
				copyItem.ID = uint64(1000 + i)
				p.CashflowItems = append(p.CashflowItems, copyItem)
			}
		}},
	}
	basePayload := func() ExportPayload {
		var p ExportPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatalf("unmarshal base: %v", err)
		}
		return p
	}
	for _, tc := range cases {
		p := basePayload()
		tc.mutate(&p)
		edited, err := json.Marshal(p)
		if err != nil {
			t.Fatalf("%s marshal: %v", tc.name, err)
		}
		if _, err := svc.Import(ctx, owner, "t", edited, ImportModeReplace, testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("%s err = %v, want invalid argument", tc.name, err)
		}
	}

	// 记录条数上限（收益页单类记录）。
	svc.opts.MaxReturnRecords = 2
	p := basePayload()
	p.Valuations = append(p.Valuations, p.Valuations[0], p.Valuations[0])
	edited, _ := json.Marshal(p)
	if _, err := svc.Import(ctx, owner, "t", edited, ImportModeReplace, testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("valuation limit err = %v", err)
	}
	p = basePayload()
	p.CashFlows = append(p.CashFlows, p.CashFlows[0], p.CashFlows[0])
	edited, _ = json.Marshal(p)
	if _, err := svc.Import(ctx, owner, "t", edited, ImportModeReplace, testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("cashflow limit err = %v", err)
	}
	svc.opts.MaxReturnRecords = 5000

	// 失败导入不得破坏现有数据（含收益页自动核算的账户现金只读条目）。
	items, err := svc.ListItems(ctx, owner, ItemFilter{})
	if err != nil || items.Total != 2 {
		t.Fatalf("existing data after invalid imports = %+v, %v", items, err)
	}
	foundAccount := false
	for _, item := range items.Items {
		if !item.ReadOnly && item.Name == "招商银行活期" {
			foundAccount = true
		}
	}
	if !foundAccount {
		t.Fatalf("existing data after invalid imports = %+v, %v", items, err)
	}
}

func TestImportFullRestoreIncludesPortfolioAndHistoricalSnapshots(t *testing.T) {
	svc, repo := newService(t)
	ctx, owner := consented(t, svc)
	fixedCashflowNow(svc, "2025-12-15 12:00")
	if _, err := svc.CreateItem(ctx, owner, "t", ItemInput{
		Name: "旧存款", Category: domain.LedgerCategoryLiquid, SubType: "bank_current",
		AmountCents: 1_000_000, Currency: domain.LedgerCurrencyCNY, RiskType: domain.LedgerRiskCash,
	}); err != nil {
		t.Fatalf("create historical item: %v", err)
	}
	fixedCashflowNow(svc, "2026-03-15 12:00")
	member, err := svc.CreateMember(ctx, owner, "t", "配偶")
	if err != nil {
		t.Fatalf("member: %v", err)
	}
	if _, err := svc.CreateItem(ctx, owner, "t", ItemInput{
		Name: "自住房", Category: domain.LedgerCategoryFixed, SubType: "house_self",
		AmountCents: 500_000, Currency: domain.LedgerCurrencyCNY, RiskType: domain.LedgerRiskFixed,
		MemberID: &member.ID,
	}); err != nil {
		t.Fatalf("create current item: %v", err)
	}
	createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Year: "2026", Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Name: "工资", AmountCents: 2_000_000, Frequency: domain.CashflowFrequencyMonthly,
	})
	if _, err := svc.CashflowSummary(ctx, owner, "2026"); err != nil {
		t.Fatalf("cashflow summary: %v", err)
	}

	stock, err := svc.CreateAsset(ctx, owner, "t", AssetInput{
		Symbol: "600519", Alias: "茅台", Kind: domain.LedgerAssetStock,
		Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY,
	})
	if err != nil {
		t.Fatalf("create stock: %v", err)
	}
	fund, err := svc.CreateAsset(ctx, owner, "t", AssetInput{
		Symbol: "110011", Alias: "易方达", Kind: domain.LedgerAssetFundOTC,
		Market: domain.LedgerMarketOTC, Currency: domain.LedgerCurrencyCNY,
	})
	if err != nil {
		t.Fatalf("create fund: %v", err)
	}
	archivedAsset, err := svc.CreateAsset(ctx, owner, "t", AssetInput{
		Symbol: "000001", Alias: "旧银行", Kind: domain.LedgerAssetStock,
		Market: domain.LedgerMarketSZ, Currency: domain.LedgerCurrencyCNY,
	})
	if err != nil {
		t.Fatalf("create archived asset: %v", err)
	}
	archived := true
	if _, err := svc.UpdateAsset(ctx, owner, "t", archivedAsset.ID, AssetPatchInput{Archived: &archived}); err != nil {
		t.Fatalf("archive asset: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 500_000, FeeCents: 500,
		Note: "首笔", MemberID: &member.ID,
	}); err != nil {
		t.Fatalf("buy trade: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-02-05", Direction: domain.LedgerTradeSell,
		SharesScaled: 500_000, PriceScaled: 600_000, FeeCents: 300, Note: "卖出",
	}); err != nil {
		t.Fatalf("sell trade: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: fund.ID, TradeDate: "2026-02-10", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, UnknownPrice: true, Note: "待确认", MemberID: &member.ID,
	}); err != nil {
		t.Fatalf("pending trade: %v", err)
	}
	if _, err := svc.SetCashAccount(ctx, owner, "t", CashAccountView{
		Currency: domain.LedgerCurrencyCNY, OpeningDate: "2026-01-01", OpeningCents: 2_000_000,
	}); err != nil {
		t.Fatalf("cny cash account: %v", err)
	}
	if _, err := svc.SetCashAccount(ctx, owner, "t", CashAccountView{
		Currency: domain.LedgerCurrencyUSD, OpeningDate: "2026-01-02", OpeningCents: 50_000,
	}); err != nil {
		t.Fatalf("usd cash account: %v", err)
	}
	if _, err := svc.CreateCashAdjustment(ctx, owner, "t", CashAdjustmentInput{
		Symbol: "600519", Kind: domain.LedgerCashDividend, AdjustDate: "2026-02-10",
		AmountCents: 10_000, Note: "现金分红", MemberID: &member.ID,
	}); err != nil {
		t.Fatalf("dividend adjustment: %v", err)
	}
	if _, err := svc.CreateCashAdjustment(ctx, owner, "t", CashAdjustmentInput{
		Kind: domain.LedgerCashOther, AdjustDate: "2026-02-11", AmountCents: 500, Note: "利息",
	}); err != nil {
		t.Fatalf("interest adjustment: %v", err)
	}

	raw, _, err := svc.Export(ctx, owner, "t", testExportPassphrase)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	raw = decryptedExport(t, raw)
	var payload ExportPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	if len(payload.PortfolioAssets) != 3 || len(payload.Trades) != 3 ||
		len(payload.CashAccounts) != 2 || len(payload.CashAdjustments) != 2 {
		t.Fatalf("export portfolio counts = assets:%d trades:%d accounts:%d adjustments:%d",
			len(payload.PortfolioAssets), len(payload.Trades), len(payload.CashAccounts), len(payload.CashAdjustments))
	}
	if len(payload.CashflowAutoRecords) == 0 {
		t.Fatal("export missing cashflow auto records")
	}
	exportedPeriods := map[string]bool{}
	for _, snap := range payload.Snapshots {
		exportedPeriods[snap.Period] = true
	}
	if !exportedPeriods["2025-12"] || !exportedPeriods["2026-03"] {
		t.Fatalf("export snapshots should include all periods, got %+v", exportedPeriods)
	}

	// 覆盖前新增的多余数据应被清空。
	extraAsset, err := svc.CreateAsset(ctx, owner, "t", AssetInput{
		Symbol: "999999", Alias: "多余资产", Kind: domain.LedgerAssetStock,
		Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY,
	})
	if err != nil {
		t.Fatalf("extra asset: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: extraAsset.ID, TradeDate: "2026-03-01", Direction: domain.LedgerTradeBuy,
		SharesScaled: 10_000, PriceScaled: 100_000, Note: "多余交易",
	}); err != nil {
		t.Fatalf("extra trade: %v", err)
	}
	if _, err := svc.CreateCashAdjustment(ctx, owner, "t", CashAdjustmentInput{
		Symbol: "999999", Kind: domain.LedgerCashOther, AdjustDate: "2026-03-01",
		AmountCents: 100, Note: "多余调整",
	}); err != nil {
		t.Fatalf("extra adjustment: %v", err)
	}
	if _, err := svc.SetCashAccount(ctx, owner, "t", CashAccountView{
		Currency: domain.LedgerCurrencyHKD, OpeningDate: "2026-03-01", OpeningCents: 1_000,
	}); err != nil {
		t.Fatalf("extra cash account: %v", err)
	}
	if _, err := svc.CreateItem(ctx, owner, "t", validInput()); err != nil {
		t.Fatalf("extra item: %v", err)
	}

	result, err := svc.Import(ctx, owner, "t", raw, ImportModeReplace, testExportPassphrase)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if result.Items != 2 || result.Members != 1 || result.Snapshots != len(payload.Snapshots) ||
		result.CashflowItems != 1 || result.CashflowEntries != len(payload.CashflowEntries) ||
		result.CashflowAutoRecords != len(payload.CashflowAutoRecords) ||
		result.PortfolioAssets != 3 || result.Trades != 3 ||
		result.CashAccounts != 2 || result.CashAdjustments != 2 {
		t.Fatalf("import result = %+v", result)
	}

	items, err := svc.ListItems(ctx, owner, ItemFilter{})
	if err != nil || items.Total != 4 {
		t.Fatalf("items after import = %+v, %v", items, err)
	}
	manualCount, autoCount := 0, 0
	for _, item := range items.Items {
		if item.ReadOnly {
			autoCount++
		} else {
			manualCount++
		}
	}
	if manualCount != 2 || autoCount != 2 {
		t.Fatalf("items after import = %+v, %v", items, err)
	}
	members, err := svc.ListMembers(ctx, owner)
	if err != nil || len(members) != 1 || members[0].Name != "配偶" {
		t.Fatalf("members after import = %+v, %v", members, err)
	}
	restoredMemberID := members[0].ID

	assets, err := svc.ListAssets(ctx, owner)
	if err != nil || len(assets) != 3 {
		t.Fatalf("assets after import = %+v, %v", assets, err)
	}
	assetBySymbol := map[string]AssetView{}
	for _, asset := range assets {
		assetBySymbol[asset.Symbol] = asset
	}
	if _, exists := assetBySymbol["999999"]; exists {
		t.Fatal("extra asset should be cleared")
	}
	if got := assetBySymbol["600519"]; got.Alias != "茅台" || got.Kind != domain.LedgerAssetStock ||
		got.Market != domain.LedgerMarketSH || got.Currency != domain.LedgerCurrencyCNY || got.Archived {
		t.Fatalf("restored stock = %+v", got)
	}
	if got := assetBySymbol["110011"]; got.Alias != "易方达" || got.Kind != domain.LedgerAssetFundOTC ||
		got.Market != domain.LedgerMarketOTC || got.Archived {
		t.Fatalf("restored fund = %+v", got)
	}
	if got := assetBySymbol["000001"]; got.Alias != "旧银行" || !got.Archived {
		t.Fatalf("restored archived asset = %+v", got)
	}

	trades, err := svc.ListTrades(ctx, owner)
	if err != nil || len(trades) != 3 {
		t.Fatalf("trades after import = %+v, %v", trades, err)
	}
	tradeByNote := map[string]TradeView{}
	for _, trade := range trades {
		tradeByNote[trade.Note] = trade
	}
	buy := tradeByNote["首笔"]
	if buy.AssetID != assetBySymbol["600519"].ID || buy.MemberID == nil ||
		*buy.MemberID != restoredMemberID || buy.MemberName != "配偶" ||
		buy.SharesScaled != 1_000_000 || buy.PriceScaled != 500_000 || buy.FeeCents != 500 ||
		buy.AmountCents != 500_000 || buy.Status != domain.LedgerTradeConfirmed {
		t.Fatalf("restored buy trade = %+v", buy)
	}
	sell := tradeByNote["卖出"]
	if sell.MemberID != nil || sell.MemberName != "" || sell.SharesScaled != 500_000 ||
		sell.PriceScaled != 600_000 || sell.AmountCents != 300_000 {
		t.Fatalf("restored sell trade = %+v", sell)
	}
	pending := tradeByNote["待确认"]
	if pending.AssetID != assetBySymbol["110011"].ID || pending.Status != domain.LedgerTradePendingNAV ||
		pending.PriceScaled != 0 || pending.AmountCents != 0 || pending.MemberID == nil ||
		*pending.MemberID != restoredMemberID {
		t.Fatalf("restored pending trade = %+v", pending)
	}

	account, err := svc.GetCashAccount(ctx, owner)
	if err != nil || account.OpeningCents != 2_000_000 || account.OpeningDate != "2026-01-01" {
		t.Fatalf("restored cny cash account = %+v, %v", account, err)
	}
	cashAccounts, err := svc.loadCashAccounts(ctx, owner)
	if err != nil || len(cashAccounts) != 2 {
		t.Fatalf("restored cash accounts = %+v, %v", cashAccounts, err)
	}
	cashByCurrency := map[string]CashAccountView{}
	for _, ca := range cashAccounts {
		cashByCurrency[ca.Currency] = ca
	}
	if got := cashByCurrency[domain.LedgerCurrencyUSD]; got.OpeningCents != 50_000 || got.OpeningDate != "2026-01-02" {
		t.Fatalf("restored usd cash account = %+v", got)
	}
	if got, _ := repo.GetCashAccount(ctx, owner, domain.LedgerCurrencyHKD); got != nil {
		t.Fatal("extra cash account should be cleared")
	}

	adjustments, err := svc.ListCashAdjustments(ctx, owner)
	if err != nil || len(adjustments) != 2 {
		t.Fatalf("restored cash adjustments = %+v, %v", adjustments, err)
	}
	adjustByNote := map[string]CashAdjustmentView{}
	for _, adj := range adjustments {
		adjustByNote[adj.Note] = adj
	}
	dividend := adjustByNote["现金分红"]
	if dividend.Symbol != "600519" || dividend.Kind != domain.LedgerCashDividend ||
		dividend.AmountCents != 10_000 || dividend.MemberID == nil ||
		*dividend.MemberID != restoredMemberID || dividend.MemberName != "配偶" {
		t.Fatalf("restored dividend adjustment = %+v", dividend)
	}
	interest := adjustByNote["利息"]
	if interest.Symbol != "" || interest.MemberID != nil || interest.AmountCents != 500 {
		t.Fatalf("restored interest adjustment = %+v", interest)
	}

	snaps2025, err := svc.Snapshots(ctx, owner, "2025")
	if err != nil || len(snaps2025) != 1 || snaps2025[0].Period != "2025-12" ||
		snaps2025[0].Payload.TotalAssetCents != 1_000_000 {
		t.Fatalf("restored 2025 snapshots = %+v, %v", snaps2025, err)
	}
	snapsAll, err := svc.Snapshots(ctx, owner, "all")
	if err != nil || len(snapsAll) != len(payload.Snapshots) {
		t.Fatalf("restored all snapshots = %d, %v", len(snapsAll), err)
	}
	snapByPeriod := map[string]SnapshotView{}
	for _, snap := range snapsAll {
		snapByPeriod[snap.Period] = snap
	}
	if got := snapByPeriod["2026-03"].Payload.TotalAssetCents; got != 3_559_700 {
		t.Fatalf("recomputed current snapshot total = %d", got)
	}

	flowItems, err := svc.loadCashflowItems(ctx, svc.repo, owner)
	if err != nil || len(flowItems) != 1 {
		t.Fatalf("restored cashflow items = %+v, %v", flowItems, err)
	}
	entries, err := svc.loadAllCashflowEntries(ctx, svc.repo, owner)
	if err != nil || len(entries) != len(payload.CashflowEntries) {
		t.Fatalf("restored cashflow entries = %d, %v", len(entries), err)
	}
	for _, entry := range entries {
		if entry.ItemID != flowItems[0].ID {
			t.Fatalf("restored entry item mapping = %d, want %d", entry.ItemID, flowItems[0].ID)
		}
	}
	marks, err := repo.ListAllCashflowAutoRecords(ctx, owner)
	if err != nil || len(marks) != len(payload.CashflowAutoRecords) {
		t.Fatalf("restored cashflow auto records = %d, %v", len(marks), err)
	}
	for _, mark := range marks {
		if mark.ItemID != flowItems[0].ID {
			t.Fatalf("restored auto record item mapping = %d, want %d", mark.ItemID, flowItems[0].ID)
		}
	}
}

func TestImportMergeMapsExistingPortfolioAssets(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	owner1 := svc.OwnerRef(21)
	owner2 := svc.OwnerRef(22)
	for _, owner := range []string{owner1, owner2} {
		if _, err := svc.AcceptConsent(ctx, owner, domain.LedgerConsentPolicyVersion, "ip", "t"); err != nil {
			t.Fatalf("consent: %v", err)
		}
	}
	fixedCashflowNow(svc, "2026-03-15 12:00")

	existingAsset, err := svc.CreateAsset(ctx, owner1, "t", AssetInput{
		Symbol: "600519", Alias: "原有名称", Kind: domain.LedgerAssetStock,
		Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY,
	})
	if err != nil {
		t.Fatalf("owner1 asset: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner1, "t", TradeInput{
		AssetID: existingAsset.ID, TradeDate: "2026-01-02", Direction: domain.LedgerTradeBuy,
		SharesScaled: 100_000, PriceScaled: 100_000, Note: "原有交易",
	}); err != nil {
		t.Fatalf("owner1 trade: %v", err)
	}

	srcStock, err := svc.CreateAsset(ctx, owner2, "t", AssetInput{
		Symbol: "600519", Alias: "导入名称", Kind: domain.LedgerAssetStock,
		Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY,
	})
	if err != nil {
		t.Fatalf("owner2 stock: %v", err)
	}
	srcFund, err := svc.CreateAsset(ctx, owner2, "t", AssetInput{
		Symbol: "110011", Alias: "导入基金", Kind: domain.LedgerAssetFundOTC,
		Market: domain.LedgerMarketOTC, Currency: domain.LedgerCurrencyCNY,
	})
	if err != nil {
		t.Fatalf("owner2 fund: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner2, "t", TradeInput{
		AssetID: srcStock.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 200_000, PriceScaled: 200_000, Note: "导入股票交易",
	}); err != nil {
		t.Fatalf("owner2 stock trade: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner2, "t", TradeInput{
		AssetID: srcFund.ID, TradeDate: "2026-01-06", Direction: domain.LedgerTradeBuy,
		SharesScaled: 300_000, PriceScaled: 100_000, Note: "导入基金交易",
	}); err != nil {
		t.Fatalf("owner2 fund trade: %v", err)
	}
	if _, err := svc.SetCashAccount(ctx, owner2, "t", CashAccountView{
		Currency: domain.LedgerCurrencyCNY, OpeningDate: "2026-01-01", OpeningCents: 300_000,
	}); err != nil {
		t.Fatalf("owner2 cash account: %v", err)
	}
	if _, err := svc.CreateCashAdjustment(ctx, owner2, "t", CashAdjustmentInput{
		Symbol: "110011", Kind: domain.LedgerCashDividend, AdjustDate: "2026-02-01",
		AmountCents: 1_000, Note: "导入分红",
	}); err != nil {
		t.Fatalf("owner2 adjustment: %v", err)
	}
	raw, _, err := svc.Export(ctx, owner2, "t", testExportPassphrase)
	if err != nil {
		t.Fatalf("owner2 export: %v", err)
	}

	result, err := svc.Import(ctx, owner1, "t", raw, ImportModeMerge, testExportPassphrase)
	if err != nil {
		t.Fatalf("merge import: %v", err)
	}
	if result.PortfolioAssets != 1 || result.Trades != 2 || result.CashAccounts != 1 || result.CashAdjustments != 1 {
		t.Fatalf("merge result = %+v", result)
	}
	assets, err := svc.ListAssets(ctx, owner1)
	if err != nil || len(assets) != 2 {
		t.Fatalf("merged assets = %+v, %v", assets, err)
	}
	assetBySymbol := map[string]AssetView{}
	for _, asset := range assets {
		assetBySymbol[asset.Symbol] = asset
	}
	if got := assetBySymbol["600519"]; got.ID != existingAsset.ID || got.Alias != "原有名称" {
		t.Fatalf("existing asset should be reused: %+v", got)
	}
	if _, ok := assetBySymbol["110011"]; !ok {
		t.Fatal("new asset should be added")
	}
	trades, err := svc.ListTrades(ctx, owner1)
	if err != nil || len(trades) != 3 {
		t.Fatalf("merged trades = %+v, %v", trades, err)
	}
	for _, trade := range trades {
		if trade.Note == "导入股票交易" && trade.AssetID != existingAsset.ID {
			t.Fatalf("merged trade should map to existing asset: %+v", trade)
		}
		if trade.Note == "导入基金交易" && trade.AssetID != assetBySymbol["110011"].ID {
			t.Fatalf("merged fund trade asset mapping: %+v", trade)
		}
	}
	account, err := svc.GetCashAccount(ctx, owner1)
	if err != nil || account.OpeningCents != 300_000 {
		t.Fatalf("merged cash account = %+v, %v", account, err)
	}
	adjustments, err := svc.ListCashAdjustments(ctx, owner1)
	if err != nil || len(adjustments) != 1 || adjustments[0].Note != "导入分红" {
		t.Fatalf("merged adjustments = %+v, %v", adjustments, err)
	}
}

func TestImportPortfolioValidationAndLimits(t *testing.T) {
	svc, _ := newService(t)
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx, owner := consented(t, svc)
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{
		Symbol: "600519", Alias: "茅台", Kind: domain.LedgerAssetStock,
		Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY,
	}); err != nil {
		t.Fatalf("asset: %v", err)
	}
	stock, _ := svc.repo.GetAssetBySymbol(ctx, owner, "600519")
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 100_000, FeeCents: 100, Note: "买入",
	}); err != nil {
		t.Fatalf("trade: %v", err)
	}
	if _, err := svc.SetCashAccount(ctx, owner, "t", CashAccountView{
		Currency: domain.LedgerCurrencyCNY, OpeningDate: "2026-01-01", OpeningCents: 1_000_000,
	}); err != nil {
		t.Fatalf("cash account: %v", err)
	}
	if _, err := svc.CreateCashAdjustment(ctx, owner, "t", CashAdjustmentInput{
		Symbol: "600519", Kind: domain.LedgerCashDividend, AdjustDate: "2026-01-06",
		AmountCents: 1_000, Note: "分红",
	}); err != nil {
		t.Fatalf("adjustment: %v", err)
	}
	flowItem := createFlowItem(t, svc, ctx, owner, CashflowItemInput{
		Year: "2026", Direction: domain.CashflowDirectionIncome, Kind: domain.CashflowKindSalary,
		Name: "工资", AmountCents: 2_000_000, Frequency: domain.CashflowFrequencyMonthly,
	})
	if _, err := svc.CashflowSummary(ctx, owner, "2026"); err != nil {
		t.Fatalf("cashflow summary: %v", err)
	}
	raw, _, err := svc.Export(ctx, owner, "t", testExportPassphrase)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	raw = decryptedExport(t, raw)

	cases := []struct {
		name   string
		mutate func(*ExportPayload)
	}{
		{"asset zero id", func(p *ExportPayload) { p.PortfolioAssets[0].ID = 0 }},
		{"asset duplicate id", func(p *ExportPayload) { p.PortfolioAssets = append(p.PortfolioAssets, p.PortfolioAssets[0]) }},
		{"asset bad symbol", func(p *ExportPayload) { p.PortfolioAssets[0].Symbol = "bad symbol!" }},
		{"asset duplicate symbol", func(p *ExportPayload) {
			copyAsset := p.PortfolioAssets[0]
			copyAsset.ID = 999
			p.PortfolioAssets = append(p.PortfolioAssets, copyAsset)
		}},
		{"asset bad kind", func(p *ExportPayload) { p.PortfolioAssets[0].Kind = "weird" }},
		{"asset bad currency", func(p *ExportPayload) { p.PortfolioAssets[0].Currency = "XYZ" }},
		{"asset long alias", func(p *ExportPayload) { p.PortfolioAssets[0].Alias = strings.Repeat("名", MaxNameLen+1) }},
		{"asset identifier alias", func(p *ExportPayload) { p.PortfolioAssets[0].Alias = "13800001111" }},
		{"trade unknown asset id", func(p *ExportPayload) { p.Trades[0].AssetID = 9999 }},
		{"trade asset symbol mismatch", func(p *ExportPayload) { p.Trades[0].Symbol = "000001" }},
		{"trade missing asset", func(p *ExportPayload) {
			p.Trades[0].AssetID = 0
			p.Trades[0].Symbol = ""
		}},
		{"trade empty date", func(p *ExportPayload) { p.Trades[0].TradeDate = "" }},
		{"trade bad date", func(p *ExportPayload) { p.Trades[0].TradeDate = "2026-02-30" }},
		{"trade bad direction", func(p *ExportPayload) { p.Trades[0].Direction = "hold" }},
		{"trade zero shares", func(p *ExportPayload) { p.Trades[0].SharesScaled = 0 }},
		{"trade shares precision", func(p *ExportPayload) { p.Trades[0].SharesScaled++ }},
		{"trade negative fee", func(p *ExportPayload) { p.Trades[0].FeeCents = -1 }},
		{"trade long note", func(p *ExportPayload) { p.Trades[0].Note = strings.Repeat("好", MaxReturnNoteLen+1) }},
		{"trade identifier note", func(p *ExportPayload) { p.Trades[0].Note = "13800001111" }},
		{"trade bad status", func(p *ExportPayload) { p.Trades[0].Status = "weird" }},
		{"trade pending on stock", func(p *ExportPayload) {
			p.Trades[0].Status = domain.LedgerTradePendingNAV
			p.Trades[0].PriceScaled = 0
			p.Trades[0].AmountCents = 0
			p.Trades[0].FeeCents = 0
		}},
		{"trade pending with price", func(p *ExportPayload) {
			p.PortfolioAssets = append(p.PortfolioAssets, AssetView{
				ID: 2, Symbol: "110011", Alias: "基金", Kind: domain.LedgerAssetFundOTC,
				Market: domain.LedgerMarketOTC, Currency: domain.LedgerCurrencyCNY,
			})
			p.Trades = append(p.Trades, TradeView{
				AssetID: 2, Symbol: "110011", TradeDate: "2026-02-10",
				Direction: domain.LedgerTradeBuy, Status: domain.LedgerTradePendingNAV,
				SharesScaled: 1_000_000, PriceScaled: 100_000,
			})
		}},
		{"trade bad price", func(p *ExportPayload) {
			p.Trades[0].PriceScaled = 0
			p.Trades[0].AmountCents = 0
		}},
		{"trade amount mismatch", func(p *ExportPayload) { p.Trades[0].AmountCents++ }},
		{"trade member identifier", func(p *ExportPayload) {
			memberID := uint64(1)
			p.Trades[0].MemberID = &memberID
			p.Trades[0].MemberName = "13800001111"
		}},
		{"cash account bad currency", func(p *ExportPayload) { p.CashAccounts[0].Currency = "XYZ" }},
		{"cash account duplicate currency", func(p *ExportPayload) { p.CashAccounts = append(p.CashAccounts, p.CashAccounts[0]) }},
		{"cash account empty date", func(p *ExportPayload) { p.CashAccounts[0].OpeningDate = "" }},
		{"cash account bad date", func(p *ExportPayload) { p.CashAccounts[0].OpeningDate = "2026-13-01" }},
		{"cash account negative amount", func(p *ExportPayload) { p.CashAccounts[0].OpeningCents = -1 }},
		{"cash account too large", func(p *ExportPayload) { p.CashAccounts[0].OpeningCents = MaxAmountCents + 1 }},
		{"cash adjustment unknown asset", func(p *ExportPayload) { p.CashAdjustments[0].Symbol = "999999" }},
		{"cash adjustment bad kind", func(p *ExportPayload) { p.CashAdjustments[0].Kind = "weird" }},
		{"cash adjustment empty date", func(p *ExportPayload) { p.CashAdjustments[0].AdjustDate = "" }},
		{"cash adjustment zero amount", func(p *ExportPayload) { p.CashAdjustments[0].AmountCents = 0 }},
		{"cash adjustment long note", func(p *ExportPayload) {
			p.CashAdjustments[0].Note = strings.Repeat("好", MaxReturnNoteLen+1)
		}},
		{"cash adjustment identifier note", func(p *ExportPayload) { p.CashAdjustments[0].Note = "13800001111" }},
		{"cash adjustment member identifier", func(p *ExportPayload) {
			p.CashAdjustments[0].MemberID = &flowItem.ID
			p.CashAdjustments[0].MemberName = "13800001111"
		}},
		{"auto record unknown item", func(p *ExportPayload) { p.CashflowAutoRecords[0].ItemID = 9999 }},
		{"auto record bad month", func(p *ExportPayload) { p.CashflowAutoRecords[0].Month = "2026/01" }},
		{"auto record future month", func(p *ExportPayload) { p.CashflowAutoRecords[0].Month = "2099-01" }},
		{"auto record year mismatch", func(p *ExportPayload) { p.CashflowAutoRecords[0].Month = "2025-01" }},
		{"auto record duplicate", func(p *ExportPayload) {
			p.CashflowAutoRecords = append(p.CashflowAutoRecords, p.CashflowAutoRecords[0])
		}},
		{"too many assets", func(p *ExportPayload) {
			for i := 0; len(p.PortfolioAssets) <= MaxAssets; i++ {
				copyAsset := p.PortfolioAssets[0]
				copyAsset.ID = uint64(1000 + i)
				copyAsset.Symbol = "S" + strconv.Itoa(i)
				p.PortfolioAssets = append(p.PortfolioAssets, copyAsset)
			}
		}},
	}
	basePayload := func() ExportPayload {
		var p ExportPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatalf("unmarshal base: %v", err)
		}
		return p
	}
	for _, tc := range cases {
		p := basePayload()
		tc.mutate(&p)
		edited, err := json.Marshal(p)
		if err != nil {
			t.Fatalf("%s marshal: %v", tc.name, err)
		}
		if _, err := svc.Import(ctx, owner, "t", edited, ImportModeReplace, testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("%s err = %v, want invalid argument", tc.name, err)
		}
	}

	// 交易与资产数量上限。
	svc.opts.MaxReturnRecords = 1
	p := basePayload()
	p.Trades = append(p.Trades, p.Trades[0])
	if _, err := svc.Import(ctx, owner, "t", mustJSON(t, p), ImportModeReplace, testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("trade limit err = %v", err)
	}
	svc.opts.MaxReturnRecords = 5000
	svc.opts.MaxItems = 3

	// 合并模式叠加已有交易后超限应拒绝且不破坏现有数据。
	other := svc.OwnerRef(66)
	if _, err := svc.AcceptConsent(ctx, other, domain.LedgerConsentPolicyVersion, "ip", "t"); err != nil {
		t.Fatalf("other consent: %v", err)
	}
	otherAsset, err := svc.CreateAsset(ctx, other, "t", AssetInput{
		Symbol: "000002", Alias: "其他", Kind: domain.LedgerAssetStock,
		Market: domain.LedgerMarketSZ, Currency: domain.LedgerCurrencyCNY,
	})
	if err != nil {
		t.Fatalf("other asset: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, other, "t", TradeInput{
		AssetID: otherAsset.ID, TradeDate: "2026-01-08", Direction: domain.LedgerTradeBuy,
		SharesScaled: 100_000, PriceScaled: 100_000, Note: "其他交易",
	}); err != nil {
		t.Fatalf("other trade: %v", err)
	}
	otherRaw, _, err := svc.Export(ctx, other, "t", testExportPassphrase)
	if err != nil {
		t.Fatalf("other export: %v", err)
	}
	svc.opts.MaxReturnRecords = 1
	if _, err := svc.Import(ctx, owner, "t", otherRaw, ImportModeMerge, testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("merge trade limit err = %v", err)
	}
	svc.opts.MaxReturnRecords = 5000

	assets, err := svc.ListAssets(ctx, owner)
	if err != nil || len(assets) != 1 || assets[0].Symbol != "600519" {
		t.Fatalf("existing data after rejected imports = %+v, %v", assets, err)
	}
	trades, err := svc.ListTrades(ctx, owner)
	if err != nil || len(trades) != 1 || trades[0].Note != "买入" {
		t.Fatalf("existing trades after rejected imports = %+v, %v", trades, err)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}

func TestImportDanglingMemberForPortfolioAndInsurance(t *testing.T) {
	svc, _ := newService(t)
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx, owner := consented(t, svc)
	member, err := svc.CreateMember(ctx, owner, "t", "配偶")
	if err != nil {
		t.Fatalf("member: %v", err)
	}
	asset, err := svc.CreateAsset(ctx, owner, "t", AssetInput{
		Symbol: "600519", Alias: "茅台", Kind: domain.LedgerAssetStock,
		Market: domain.LedgerMarketSH, Currency: domain.LedgerCurrencyCNY,
	})
	if err != nil {
		t.Fatalf("asset: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: asset.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 100_000, MemberID: &member.ID,
	}); err != nil {
		t.Fatalf("trade: %v", err)
	}
	if _, err := svc.CreateCashAdjustment(ctx, owner, "t", CashAdjustmentInput{
		Symbol: "600519", Kind: domain.LedgerCashDividend, AdjustDate: "2026-01-06",
		AmountCents: 1_000, MemberID: &member.ID,
	}); err != nil {
		t.Fatalf("adjustment: %v", err)
	}
	if _, err := svc.CreateInsurancePolicy(ctx, owner, "t", InsurancePolicyInput{
		Name: "医疗险", Company: "保险公司", MemberID: &member.ID,
		Category: "medical", Frequency: domain.LedgerInsuranceYearly,
		AmountCents: 100_000, CoverageCents: 1_000_000,
	}); err != nil {
		t.Fatalf("insurance: %v", err)
	}
	raw, _, err := svc.Export(ctx, owner, "t", testExportPassphrase)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	raw = decryptedExport(t, raw)
	var payload ExportPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	danglingID := uint64(9999)
	payload.Trades[0].MemberID = &danglingID
	payload.Trades[0].MemberName = "已删除成员"
	payload.CashAdjustments[0].MemberID = &danglingID
	payload.CashAdjustments[0].MemberName = "已删除成员"
	payload.InsurancePolicies[0].MemberID = &danglingID
	payload.InsurancePolicies[0].InsuredName = "已删除成员"

	if _, err := svc.Import(ctx, owner, "t", mustJSON(t, payload), ImportModeReplace, testExportPassphrase); err != nil {
		t.Fatalf("import with dangling members: %v", err)
	}
	trades, err := svc.ListTrades(ctx, owner)
	if err != nil || len(trades) != 1 || trades[0].MemberID != nil || trades[0].MemberName != "已删除成员" {
		t.Fatalf("restored dangling trade = %+v, %v", trades, err)
	}
	adjustments, err := svc.ListCashAdjustments(ctx, owner)
	if err != nil || len(adjustments) != 1 || adjustments[0].MemberID != nil ||
		adjustments[0].MemberName != "已删除成员" {
		t.Fatalf("restored dangling adjustment = %+v, %v", adjustments, err)
	}
	policies, err := svc.ListInsurancePolicies(ctx, owner)
	if err != nil || len(policies) != 1 || policies[0].MemberID != nil ||
		policies[0].InsuredName != "已删除成员" {
		t.Fatalf("restored dangling policy = %+v, %v", policies, err)
	}
}

// TestExportEnvelopeAndImportPassphrase 验证导出文件为口令加密信封、导入按口令
// 解密恢复，且错误/缺失口令与历史明文文件的兼容行为。
func TestExportEnvelopeAndImportPassphrase(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	if _, err := svc.CreateItem(ctx, owner, "t", validInput()); err != nil {
		t.Fatalf("create: %v", err)
	}

	raw, _, err := svc.Export(ctx, owner, "t", testExportPassphrase)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if !security.IsEncryptedExport(raw) || strings.Contains(string(raw), "招商银行活期") {
		t.Fatal("export must be an encrypted envelope without plaintext")
	}

	if _, err := svc.CreateItem(ctx, owner, "t", ItemInput{
		Name: "多余资产", Category: domain.LedgerCategoryLiquid, SubType: "bank_current",
		AmountCents: 1_000, Currency: domain.LedgerCurrencyCNY, RiskType: domain.LedgerRiskCash,
	}); err != nil {
		t.Fatalf("extra item: %v", err)
	}

	// 正确口令可完整恢复。
	result, err := svc.Import(ctx, owner, "t", raw, ImportModeReplace, testExportPassphrase)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if result.Items != 1 {
		t.Fatalf("import result = %+v", result)
	}

	// 错误口令与缺失口令统一按参数错误拒绝，不区分具体原因。
	if _, err := svc.Import(ctx, owner, "t", raw, ImportModeReplace, "wrong-pass-999"); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("wrong passphrase err = %v", err)
	}
	if _, err := svc.Import(ctx, owner, "t", raw, ImportModeReplace, ""); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("missing passphrase err = %v", err)
	}

	// 历史明文导出文件仍可直接导入（passphrase 忽略）。
	plain, err := security.OpenExportEnvelope(testExportPassphrase, raw)
	if err != nil {
		t.Fatalf("open envelope: %v", err)
	}
	if _, err := svc.Import(ctx, owner, "t", plain, ImportModeReplace, ""); err != nil {
		t.Fatalf("legacy plaintext import: %v", err)
	}

	// 弱口令导出直接拒绝。
	if _, _, err := svc.Export(ctx, owner, "t", "short"); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("weak passphrase export err = %v", err)
	}
}

func TestImportSkipsLegacyInvestmentItems(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	if _, err := svc.CreateItem(ctx, owner, "t", validInput()); err != nil {
		t.Fatalf("create item: %v", err)
	}
	raw, _, err := svc.Export(ctx, owner, "t", testExportPassphrase)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	raw = decryptedExport(t, raw)
	var payload ExportPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	payload.Items = append(payload.Items, ItemView{
		ID: 88, Name: "旧基金", Category: domain.LedgerCategoryInvestment, SubType: "fund",
		AmountCents: 500_000, Currency: domain.LedgerCurrencyCNY,
		RiskType: domain.LedgerRiskLong, Version: 1,
	})
	edited, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	result, err := svc.Import(ctx, owner, "t", edited, ImportModeReplace, testExportPassphrase)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if result.Items != 1 {
		t.Fatalf("imported items = %d, want 1", result.Items)
	}
	items, err := svc.ListItems(ctx, owner, ItemFilter{})
	if err != nil || items.Total != 1 || len(items.Items) != 1 || items.Items[0].Name != "招商银行活期" {
		t.Fatalf("items after import = %+v, %v", items, err)
	}
}
