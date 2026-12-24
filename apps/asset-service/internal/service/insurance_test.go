package service

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"peak/libs/domain"
	bizerr "peak/libs/errors"
	"peak/libs/security"
)

func validInsuranceInput() InsurancePolicyInput {
	return InsurancePolicyInput{
		Name: "百万医疗险", Company: "平安保险",
		Category: domain.LedgerInsuranceMedical, Frequency: domain.LedgerInsuranceYearly,
		AmountCents: 120_000, CoverageCents: 4_000_000,
	}
}

func TestInsurancePolicyLifecycle(t *testing.T) {
	svc, repo := newService(t)
	ctx := context.Background()
	owner := svc.OwnerRef(11)

	if _, err := svc.CreateInsurancePolicy(ctx, owner, "t", validInsuranceInput()); bizerr.CodeOf(err) != bizerr.CodeForbidden {
		t.Fatalf("create before consent err = %v", err)
	}
	if _, err := svc.ListInsurancePolicies(ctx, owner); bizerr.CodeOf(err) != bizerr.CodeForbidden {
		t.Fatalf("list before consent err = %v", err)
	}
	if _, err := svc.AcceptConsent(ctx, owner, domain.LedgerConsentPolicyVersion, "ip", "t"); err != nil {
		t.Fatalf("consent: %v", err)
	}

	// 输入校验。
	cases := []struct {
		name string
		mut  func(*InsurancePolicyInput)
	}{
		{"empty name", func(in *InsurancePolicyInput) { in.Name = " " }},
		{"long name", func(in *InsurancePolicyInput) { in.Name = strings.Repeat("保", MaxNameLen+1) }},
		{"empty company", func(in *InsurancePolicyInput) { in.Company = "" }},
		{"long company", func(in *InsurancePolicyInput) { in.Company = strings.Repeat("司", MaxNameLen+1) }},
		{"bad category", func(in *InsurancePolicyInput) { in.Category = "unknown" }},
		{"bad frequency", func(in *InsurancePolicyInput) { in.Frequency = "daily" }},
		{"zero amount", func(in *InsurancePolicyInput) { in.AmountCents = 0 }},
		{"too large", func(in *InsurancePolicyInput) { in.AmountCents = MaxAmountCents + 1 }},
		{"zero coverage", func(in *InsurancePolicyInput) { in.CoverageCents = 0 }},
		{"too large coverage", func(in *InsurancePolicyInput) { in.CoverageCents = MaxAmountCents + 1 }},
		{"id card", func(in *InsurancePolicyInput) { in.Name = "保单 110101199003072316" }},
	}
	for _, tc := range cases {
		in := validInsuranceInput()
		tc.mut(&in)
		if _, err := svc.CreateInsurancePolicy(ctx, owner, "t", in); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("%s: err = %v, want invalid argument", tc.name, err)
		}
	}
	missing := uint64(9999)
	badMember := validInsuranceInput()
	badMember.MemberID = &missing
	if _, err := svc.CreateInsurancePolicy(ctx, owner, "t", badMember); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("missing member err = %v", err)
	}

	member, err := svc.CreateMember(ctx, owner, "t", "干锅")
	if err != nil {
		t.Fatalf("member: %v", err)
	}
	in := validInsuranceInput()
	in.Frequency = domain.LedgerInsuranceMonthly
	in.MemberID = &member.ID
	created, err := svc.CreateInsurancePolicy(ctx, owner, "t", in)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Name != in.Name || created.Company != in.Company || created.InsuredName != "干锅" ||
		created.FrequencyLabel != "月度缴费" || created.CategoryLabel != "医疗" ||
		created.AnnualPremiumCents != in.AmountCents*12 || created.CoverageCents != in.CoverageCents || created.Version != 1 {
		t.Fatalf("created = %+v", created)
	}

	// 密文落库：明文不出现在任何密文字段中。
	row, err := repo.GetInsurancePolicy(ctx, owner, created.ID)
	if err != nil || row == nil {
		t.Fatalf("stored row = %+v, %v", row, err)
	}
	for _, plain := range []string{in.Name, in.Company, "干锅", "120000", "4000000"} {
		for _, cipher := range [][]byte{row.NameCipher, row.CompanyCipher, row.InsuredCipher, row.PremiumCipher, row.CoverageCipher} {
			if bytes.Contains(cipher, []byte(plain)) {
				t.Fatalf("plaintext %q leaked into ciphertext", plain)
			}
		}
	}

	// 默认频率为年度缴费。
	defaultFreq := validInsuranceInput()
	defaultFreq.Frequency = ""
	other, err := svc.CreateInsurancePolicy(ctx, owner, "t", defaultFreq)
	if err != nil || other.Frequency != domain.LedgerInsuranceYearly || other.AnnualPremiumCents != defaultFreq.AmountCents {
		t.Fatalf("default frequency = %+v, %v", other, err)
	}

	list, err := svc.ListInsurancePolicies(ctx, owner)
	if err != nil || len(list) != 2 || list[0].ID != other.ID || list[1].ID != created.ID {
		t.Fatalf("list = %+v, %v", list, err)
	}

	// MAC 与解密失败分支。
	dek, _, err := svc.dekFor(ctx, repo, owner)
	if err != nil {
		t.Fatalf("dek: %v", err)
	}
	if _, err := svc.openInsurancePolicy(dek, row); err != nil {
		t.Fatalf("open policy: %v", err)
	}
	tampered := *row
	tampered.RowMAC = append([]byte(nil), row.RowMAC...)
	tampered.RowMAC[0] ^= 0xff
	if _, err := svc.openInsurancePolicy(dek, &tampered); bizerr.CodeOf(err) != bizerr.CodeInternal {
		t.Fatalf("tampered mac err = %v", err)
	}
	// 损坏密文但重算 MAC，验证解密失败分支。
	decryptBad := *row
	decryptBad.NameCipher = append([]byte(nil), row.NameCipher...)
	decryptBad.NameCipher[len(decryptBad.NameCipher)-1] ^= 0xff
	decryptBad.RowMAC = svc.keys.RowMAC(svc.insurancePolicyRow(&decryptBad).Canonical())
	if _, err := svc.openInsurancePolicy(dek, &decryptBad); bizerr.CodeOf(err) != bizerr.CodeInternal {
		t.Fatalf("decrypt bad err = %v", err)
	}
	// 损坏金额密文（可解密但不是整数），验证数据格式分支。
	formatBad := *row
	badPremium, err := svc.keys.Seal(dek, []byte("not-a-number"), security.BuildAAD(row.OwnerRef, row.RowUID, "premium"))
	if err != nil {
		t.Fatalf("seal bad premium: %v", err)
	}
	formatBad.PremiumCipher = badPremium
	formatBad.RowMAC = svc.keys.RowMAC(svc.insurancePolicyRow(&formatBad).Canonical())
	if _, err := svc.openInsurancePolicy(dek, &formatBad); bizerr.CodeOf(err) != bizerr.CodeInternal {
		t.Fatalf("format bad err = %v", err)
	}

	// 更新：乐观锁与跨字段更新。
	update := InsurancePolicyUpdateInput{
		InsurancePolicyInput: InsurancePolicyInput{
			Name: "重疾险", Company: "中国人寿", MemberID: nil,
			Category: domain.LedgerInsuranceCritical, Frequency: domain.LedgerInsuranceQuarterly,
			AmountCents: 50_000, CoverageCents: 3_000_000,
		},
		Version: 1,
	}
	updated, err := svc.UpdateInsurancePolicy(ctx, owner, "t", created.ID, update)
	if err != nil || updated.Version != 2 || updated.InsuredName != "" ||
		updated.AnnualPremiumCents != 200_000 || updated.CoverageCents != 3_000_000 ||
		updated.Category != domain.LedgerInsuranceCritical {
		t.Fatalf("updated = %+v, %v", updated, err)
	}
	if _, err := svc.UpdateInsurancePolicy(ctx, owner, "t", created.ID, update); bizerr.CodeOf(err) != bizerr.CodeConflict {
		t.Fatalf("stale update err = %v", err)
	}
	if _, err := svc.UpdateInsurancePolicy(ctx, owner, "t", 9999, update); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("missing update err = %v", err)
	}

	if err := svc.DeleteInsurancePolicy(ctx, owner, "t", created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := svc.DeleteInsurancePolicy(ctx, owner, "t", created.ID); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("missing delete err = %v", err)
	}
	list, err = svc.ListInsurancePolicies(ctx, owner)
	if err != nil || len(list) != 1 {
		t.Fatalf("list after delete = %+v, %v", list, err)
	}
}

func TestInsuranceSummaryAndScope(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	member, err := svc.CreateMember(ctx, owner, "t", "配偶")
	if err != nil {
		t.Fatalf("member: %v", err)
	}
	selfInput := validInsuranceInput()
	selfInput.AmountCents = 100_000
	if _, err := svc.CreateInsurancePolicy(ctx, owner, "t", selfInput); err != nil {
		t.Fatalf("self policy: %v", err)
	}
	memberInput := validInsuranceInput()
	memberInput.MemberID = &member.ID
	memberInput.Frequency = domain.LedgerInsuranceMonthly
	memberInput.AmountCents = 10_000
	if _, err := svc.CreateInsurancePolicy(ctx, owner, "t", memberInput); err != nil {
		t.Fatalf("member policy: %v", err)
	}

	summary, err := svc.Summary(ctx, owner, nil)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if summary.InsurancePolicyCount != 2 || summary.InsuranceAnnualPremiumCents != 220_000 {
		t.Fatalf("insurance summary = count %d annual %d", summary.InsurancePolicyCount, summary.InsuranceAnnualPremiumCents)
	}
	var insuranceBucket SummaryMoneyBucket
	for _, b := range summary.MoneyBuckets {
		if b.Key == "insurance" {
			insuranceBucket = b
		}
	}
	if insuranceBucket.AmountCents != 220_000 || insuranceBucket.Count != 2 {
		t.Fatalf("insurance bucket = %+v", insuranceBucket)
	}

	byMember, err := svc.SummaryScoped(ctx, owner, &member.ID, false)
	if err != nil || byMember.InsurancePolicyCount != 1 || byMember.InsuranceAnnualPremiumCents != 120_000 {
		t.Fatalf("member summary = %+v, %v", byMember, err)
	}
	onlySelf, err := svc.SummaryScoped(ctx, owner, nil, true)
	if err != nil || onlySelf.InsurancePolicyCount != 1 || onlySelf.InsuranceAnnualPremiumCents != 100_000 {
		t.Fatalf("self summary = %+v, %v", onlySelf, err)
	}
}

func TestInsuranceExportImport(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)
	member, err := svc.CreateMember(ctx, owner, "t", "配偶")
	if err != nil {
		t.Fatalf("member: %v", err)
	}
	in := validInsuranceInput()
	in.MemberID = &member.ID
	in.Frequency = domain.LedgerInsuranceMonthly
	if _, err := svc.CreateInsurancePolicy(ctx, owner, "t", in); err != nil {
		t.Fatalf("create policy: %v", err)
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
	if len(payload.InsurancePolicies) != 1 || payload.InsurancePolicies[0].InsuredName != "配偶" ||
		payload.InsurancePolicies[0].AnnualPremiumCents != in.AmountCents*12 ||
		payload.InsurancePolicies[0].CoverageCents != in.CoverageCents {
		t.Fatalf("exported policies = %+v", payload.InsurancePolicies)
	}

	// 覆盖导入：清空旧数据并重新加密写入。
	result, err := svc.Import(ctx, owner, "t", raw, ImportModeReplace, testExportPassphrase)
	if err != nil || result.InsurancePolicies != 1 {
		t.Fatalf("import replace = %+v, %v", result, err)
	}
	list, err := svc.ListInsurancePolicies(ctx, owner)
	if err != nil || len(list) != 1 || list[0].Name != in.Name || list[0].InsuredName != "配偶" ||
		list[0].AnnualPremiumCents != in.AmountCents*12 || list[0].CoverageCents != in.CoverageCents ||
		list[0].MemberID == nil {
		t.Fatalf("imported policies = %+v, %v", list, err)
	}
	members, err := svc.ListMembers(ctx, owner)
	if err != nil || len(members) != 1 || list[0].MemberID == nil || *list[0].MemberID != members[0].ID {
		t.Fatalf("member remap = %+v / %+v, %v", list, members, err)
	}

	// 追加导入：数量累加。
	result, err = svc.Import(ctx, owner, "t", raw, ImportModeMerge, testExportPassphrase)
	if err != nil || result.InsurancePolicies != 1 {
		t.Fatalf("import merge = %+v, %v", result, err)
	}
	if list, _ := svc.ListInsurancePolicies(ctx, owner); len(list) != 2 {
		t.Fatalf("policies after merge = %d, want 2", len(list))
	}

	// 非法保单被拒绝。
	bad := ExportPayload{
		ExportedAt: time.Now().UTC(),
		InsurancePolicies: []InsurancePolicyView{{
			Name: "x", Company: "y", Category: "bad", Frequency: domain.LedgerInsuranceYearly,
			AmountCents: 1, CoverageCents: 1,
		}},
	}
	badRaw, _ := json.Marshal(bad)
	if _, err := svc.Import(ctx, owner, "t", badRaw, ImportModeReplace, testExportPassphrase); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("bad import err = %v", err)
	}
}
