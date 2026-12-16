package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"peak/libs/domain"
	bizerr "peak/libs/errors"
)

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
		Name: "基金", Category: domain.LedgerCategoryInvestment, SubType: "fund",
		AmountCents: 500_000, Currency: domain.LedgerCurrencyCNY, RiskType: domain.LedgerRiskLong,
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
	raw, _, err := svc.Export(ctx, owner, "t")
	if err != nil {
		t.Fatalf("export: %v", err)
	}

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

	result, err := svc.Import(ctx, owner, "t", importRaw, ImportModeReplace)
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
	if items.Total != 2 || len(items.Items) != 2 {
		t.Fatalf("items total = %d", items.Total)
	}
	byName := map[string]ItemView{}
	for _, it := range items.Items {
		byName[it.Name] = it
	}
	account, ok := byName["招商银行活期"]
	if !ok || account.AmountCents != 2_200_000 || account.Note != "工资卡" || account.MemberName != "配偶" {
		t.Fatalf("restored account item = %+v", account)
	}
	fund, ok := byName["基金"]
	if !ok || fund.AmountCents != 500_000 || fund.MemberID != nil {
		t.Fatalf("restored fund item = %+v", fund)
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
	if got := snapByPeriod["2026-03"].Payload.TotalAssetCents; got != 2_700_000 {
		t.Fatalf("current snapshot total = %d, want 2700000", got)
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
	raw, _, err := svc.Export(ctx, owner2, "t")
	if err != nil {
		t.Fatalf("export owner2: %v", err)
	}

	result, err := svc.Import(ctx, owner1, "t", raw, ImportModeMerge)
	if err != nil {
		t.Fatalf("merge import: %v", err)
	}
	if result.Mode != ImportModeMerge || result.Items != 1 || result.Members != 1 ||
		result.Valuations != 1 || result.CashFlows != 1 || result.CashflowItems != 1 || result.CashflowEntries != 1 {
		t.Fatalf("merge result = %+v", result)
	}
	items, err := svc.ListItems(ctx, owner1, ItemFilter{})
	if err != nil || items.Total != 2 {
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
	if _, err := svc.Import(ctx, owner1, "t", edited, ImportModeReplace); err != nil {
		t.Fatalf("replace import: %v", err)
	}
	items, err = svc.ListItems(ctx, owner1, ItemFilter{})
	if err != nil || items.Total != 2 {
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
	if _, err := svc.Import(ctx, owner1, "t", raw, ImportModeMerge); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("merge over item limit err = %v", err)
	}
	items, err = svc.ListItems(ctx, owner1, ItemFilter{})
	if err != nil || items.Total != 3 {
		t.Fatalf("items after rejected merge = %+v, %v", items, err)
	}
}

func TestImportValidationCases(t *testing.T) {
	svc, _ := newService(t)
	fixedCashflowNow(svc, "2026-03-15 12:00")
	ctx, owner := consented(t, svc)
	seedFullLedger(t, svc, ctx, owner)
	raw, _, err := svc.Export(ctx, owner, "t")
	if err != nil {
		t.Fatalf("export: %v", err)
	}

	// 未同意处理告知的用户不能导入。
	other := svc.OwnerRef(50)
	if _, err := svc.Import(ctx, other, "t", raw, ImportModeReplace); bizerr.CodeOf(err) != bizerr.CodeForbidden {
		t.Fatalf("import without consent err = %v", err)
	}
	if _, err := svc.Import(ctx, owner, "t", raw, "weird"); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("bad mode err = %v", err)
	}
	if _, err := svc.Import(ctx, owner, "t", []byte("  "), ImportModeReplace); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("empty body err = %v", err)
	}
	if _, err := svc.Import(ctx, owner, "t", []byte("{"), ImportModeReplace); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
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
		if _, err := svc.Import(ctx, owner, "t", edited, ImportModeReplace); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("%s err = %v, want invalid argument", tc.name, err)
		}
	}

	// 记录条数上限（收益页单类记录）。
	svc.opts.MaxReturnRecords = 2
	p := basePayload()
	p.Valuations = append(p.Valuations, p.Valuations[0], p.Valuations[0])
	edited, _ := json.Marshal(p)
	if _, err := svc.Import(ctx, owner, "t", edited, ImportModeReplace); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("valuation limit err = %v", err)
	}
	p = basePayload()
	p.CashFlows = append(p.CashFlows, p.CashFlows[0], p.CashFlows[0])
	edited, _ = json.Marshal(p)
	if _, err := svc.Import(ctx, owner, "t", edited, ImportModeReplace); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("cashflow limit err = %v", err)
	}
	svc.opts.MaxReturnRecords = 5000

	// 失败导入不得破坏现有数据。
	items, err := svc.ListItems(ctx, owner, ItemFilter{})
	if err != nil || items.Total != 1 || items.Items[0].Name != "招商银行活期" {
		t.Fatalf("existing data after invalid imports = %+v, %v", items, err)
	}
}
