package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"peak/apps/asset-service/internal/marketdata"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
)

func TestValuationUpsertAndList(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)

	if _, err := svc.UpsertValuation(ctx, owner, "t", ValuationInput{ValueDate: "2020-13-01", ValueCents: 100}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("bad date err = %v", err)
	}
	if _, err := svc.UpsertValuation(ctx, owner, "t", ValuationInput{ValueDate: "2020-01-01", ValueCents: 0}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("bad amount err = %v", err)
	}
	future := time.Now().In(ledgerZone).AddDate(0, 0, 1).Format(ledgerDateLayout)
	if _, err := svc.UpsertValuation(ctx, owner, "t", ValuationInput{ValueDate: future, ValueCents: 100}); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
		t.Fatalf("future date err = %v", err)
	}

	first, err := svc.UpsertValuation(ctx, owner, "t", ValuationInput{ValueDate: "2020-01-01", ValueCents: 100_00})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if first.ID == 0 || first.ValueCents != 100_00 {
		t.Fatalf("first = %+v", first)
	}
	// 同日覆盖：ID 不变、金额更新、列表仍只有一条。
	second, err := svc.UpsertValuation(ctx, owner, "t", ValuationInput{ValueDate: "2020-01-01", ValueCents: 120_00})
	if err != nil || second.ID != first.ID {
		t.Fatalf("overwrite = %+v, %v", second, err)
	}
	list, err := svc.ListValuations(ctx, owner)
	if err != nil || len(list) != 1 || list[0].ValueCents != 120_00 {
		t.Fatalf("list = %+v, %v", list, err)
	}

	// 空日期默认今天。
	todayView, err := svc.UpsertValuation(ctx, owner, "t", ValuationInput{ValueCents: 300_00})
	if err != nil || todayView.ValueDate != svc.businessToday() {
		t.Fatalf("default date = %+v, %v", todayView, err)
	}

	if err := svc.DeleteValuation(ctx, owner, "t", first.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	list, _ = svc.ListValuations(ctx, owner)
	if len(list) != 1 {
		t.Fatalf("after delete = %d", len(list))
	}
	if err := svc.DeleteValuation(ctx, owner, "t", first.ID); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("delete missing err = %v", err)
	}
}

func TestCashFlowCreateListDelete(t *testing.T) {
	svc, _ := newService(t)
	ctx, owner := consented(t, svc)

	cases := []struct {
		name string
		in   CashFlowInput
	}{
		{"bad direction", CashFlowInput{FlowDate: "2020-01-01", Direction: "move", AmountCents: 100}},
		{"zero amount", CashFlowInput{FlowDate: "2020-01-01", Direction: domain.LedgerFlowIn, AmountCents: 0}},
		{"long note", CashFlowInput{FlowDate: "2020-01-01", Direction: domain.LedgerFlowIn, AmountCents: 100, Note: strings.Repeat("备", MaxReturnNoteLen+1)}},
		{"identifier", CashFlowInput{FlowDate: "2020-01-01", Direction: domain.LedgerFlowIn, AmountCents: 100, Note: "工资 13800138000"}},
	}
	for _, tc := range cases {
		if _, err := svc.CreateCashFlow(ctx, owner, "t", tc.in); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("%s err = %v", tc.name, err)
		}
	}

	in, err := svc.CreateCashFlow(ctx, owner, "t", CashFlowInput{
		FlowDate: "2020-01-01", Direction: domain.LedgerFlowIn, AmountCents: 500_00, Note: "年终奖转入",
	})
	if err != nil || in.ID == 0 || in.Note != "年终奖转入" {
		t.Fatalf("create in = %+v, %v", in, err)
	}
	if _, err := svc.CreateCashFlow(ctx, owner, "t", CashFlowInput{
		FlowDate: "2021-01-01", Direction: domain.LedgerFlowOut, AmountCents: 100_00,
	}); err != nil {
		t.Fatalf("create out: %v", err)
	}
	flows, err := svc.ListCashFlows(ctx, owner)
	if err != nil || len(flows) != 2 {
		t.Fatalf("list flows = %+v, %v", flows, err)
	}
	if flows[0].FlowDate != "2020-01-01" || flows[1].FlowDate != "2021-01-01" {
		t.Fatalf("flows order = %+v", flows)
	}

	// 跨主体：他人查询为空、删除视为不存在。
	other := svc.OwnerRef(2)
	if _, err := svc.AcceptConsent(ctx, other, domain.LedgerConsentPolicyVersion, "127.0.0.1", "t"); err != nil {
		t.Fatalf("consent other: %v", err)
	}
	if otherFlows, _ := svc.ListCashFlows(ctx, other); len(otherFlows) != 0 {
		t.Fatalf("cross-owner flows = %d", len(otherFlows))
	}
	if err := svc.DeleteCashFlow(ctx, other, "t", in.ID); bizerr.CodeOf(err) != bizerr.CodeNotFound {
		t.Fatalf("cross-owner delete err = %v", err)
	}

	if err := svc.DeleteCashFlow(ctx, owner, "t", in.ID); err != nil {
		t.Fatalf("delete flow: %v", err)
	}
	if flows, _ = svc.ListCashFlows(ctx, owner); len(flows) != 1 {
		t.Fatalf("after delete flows = %d", len(flows))
	}
}

func TestReturnsRequiresConsent(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	owner := svc.OwnerRef(3)
	if _, err := svc.Returns(ctx, owner); bizerr.CodeOf(err) != bizerr.CodeForbidden {
		t.Fatalf("returns without consent err = %v", err)
	}
	if _, err := svc.UpsertValuation(ctx, owner, "t", ValuationInput{ValueDate: "2020-01-01", ValueCents: 100}); bizerr.CodeOf(err) != bizerr.CodeForbidden {
		t.Fatalf("valuation without consent err = %v", err)
	}
}

func TestMissingDateSummary(t *testing.T) {
	quotes := []domain.MarketQuote{
		{TradeDate: "2024-12-30"},
		{TradeDate: "2025-01-02"},
	}
	dates, ranges, total := missingDateSummary("2024-12-26", "2025-01-03", quotes)
	// 2025-01-01 为元旦休市，不计入缺失交易日。
	if total != 4 {
		t.Fatalf("missing total = %d, want 4", total)
	}
	if len(dates) != 4 || dates[0] != "2024-12-26" || dates[3] != "2025-01-03" {
		t.Fatalf("missing dates = %+v", dates)
	}
	want := []MissingRange{
		{Start: "2024-12-26", End: "2024-12-27", Count: 2},
		{Start: "2024-12-31", End: "2024-12-31", Count: 1},
		{Start: "2025-01-03", End: "2025-01-03", Count: 1},
	}
	if len(ranges) != len(want) {
		t.Fatalf("ranges = %+v", ranges)
	}
	for i := range want {
		if ranges[i] != want[i] {
			t.Fatalf("range[%d] = %+v, want %+v", i, ranges[i], want[i])
		}
	}

	// 缺失超过 10 个交易日时：兼容明细最多 10 条，但总数与区间完整。
	// 2026-01-01/02 为元旦休市，首个缺失交易日为 2026-01-05。
	allMissing, manyRanges, manyTotal := missingDateSummary("2026-01-01", "2026-01-30", nil)
	if len(allMissing) != 10 || len(manyRanges) != 1 || manyTotal != 20 {
		t.Fatalf("capped summary = dates %d, ranges %+v, total %d", len(allMissing), manyRanges, manyTotal)
	}
	if manyRanges[0].Start != "2026-01-05" || manyRanges[0].Count != manyTotal {
		t.Fatalf("many ranges = %+v total %d", manyRanges, manyTotal)
	}

	// 非法日期静默返回空结果。
	if d, r, n := missingDateSummary("bad", "2026-01-30", nil); len(d) != 0 || len(r) != 0 || n != 0 {
		t.Fatalf("bad from = %v/%v/%d", d, r, n)
	}
	if d, r, n := missingDateSummary("2026-01-01", "bad", nil); len(d) != 0 || len(r) != 0 || n != 0 {
		t.Fatalf("bad to = %v/%v/%d", d, r, n)
	}
}

func TestMissingDateSummarySkipsHolidays(t *testing.T) {
	// 2024-10-01~07 国庆休市、周末不计数；只有 10-08 是缺失交易日。
	dates, ranges, total := missingDateSummary("2024-09-30", "2024-10-08", []domain.MarketQuote{
		{TradeDate: "2024-09-30"},
	})
	if total != 1 || len(dates) != 1 || dates[0] != "2024-10-08" {
		t.Fatalf("dates=%+v total=%d, want only 2024-10-08", dates, total)
	}
	want := MissingRange{Start: "2024-10-08", End: "2024-10-08", Count: 1}
	if len(ranges) != 1 || ranges[0] != want {
		t.Fatalf("ranges=%+v, want %+v", ranges, want)
	}

	// 追加配置的临时休市同样不计入缺失交易日。
	t.Cleanup(func() { _ = marketdata.SetHolidays(nil) })
	if err := marketdata.SetHolidays([]string{"2030-06-03"}); err != nil {
		t.Fatalf("set holidays: %v", err)
	}
	_, _, total = missingDateSummary("2030-06-03", "2030-06-07", nil)
	if total != 4 {
		t.Fatalf("configured holiday missing total = %d, want 4", total)
	}
}
