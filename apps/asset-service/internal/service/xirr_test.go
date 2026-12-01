package service

import (
	"math"
	"testing"
	"time"

	"peak/libs/domain"
)

func mustDate(t *testing.T, raw string) time.Time {
	t.Helper()
	at, err := time.Parse(ledgerDateLayout, raw)
	if err != nil {
		t.Fatalf("parse date %s: %v", raw, err)
	}
	return at
}

func TestSolveIRRBasic(t *testing.T) {
	flows := []cashFlowPoint{
		{date: mustDate(t, "2020-01-01"), amount: -100},
		{date: mustDate(t, "2021-01-01"), amount: 110},
	}
	rate, ok := solveIRR(flows)
	if !ok {
		t.Fatal("expected a root")
	}
	// 整段区间只有首尾两笔，权重归一化后期望值恰为 10%。
	if math.Abs(rate-0.1) > 1e-6 {
		t.Fatalf("rate = %v, want 0.1", rate)
	}
}

func TestSolveIRRNoRootOnAllPositive(t *testing.T) {
	flows := []cashFlowPoint{
		{date: mustDate(t, "2020-01-01"), amount: 100},
		{date: mustDate(t, "2021-01-01"), amount: 110},
	}
	if _, ok := solveIRR(flows); ok {
		t.Fatal("all-positive cash flows must not produce a root")
	}
}

func TestComputeReturnsMetricsWithoutFlows(t *testing.T) {
	valuations := []ValuationView{
		{ValueDate: "2020-01-01", ValueCents: 100_00},
		{ValueDate: "2021-01-01", ValueCents: 110_00},
	}
	ratio, annualized := computeReturnsMetrics(valuations, nil)
	if ratio == nil || math.Abs(*ratio-0.1) > 1e-9 {
		t.Fatalf("ratio = %v, want 0.1", ratio)
	}
	if annualized == nil || *annualized <= 0 {
		t.Fatalf("annualized = %v, want positive", annualized)
	}
}

func TestComputeReturnsMetricsWithIntermediateFlow(t *testing.T) {
	valuations := []ValuationView{
		{ValueDate: "2020-01-01", ValueCents: 100_00},
		{ValueDate: "2021-01-01", ValueCents: 120_00},
	}
	flows := []CashFlowView{
		{FlowDate: "2020-07-01", Direction: domain.LedgerFlowIn, AmountCents: 20_00},
	}
	// 期初 100 + 追加 20 = 期末 120，收益恰为 0。
	ratio, annualized := computeReturnsMetrics(valuations, flows)
	if ratio == nil || math.Abs(*ratio) > 1e-6 {
		t.Fatalf("ratio = %v, want 0", ratio)
	}
	if annualized == nil || math.Abs(*annualized) > 1e-6 {
		t.Fatalf("annualized = %v, want 0", annualized)
	}
}

func TestComputeReturnsMetricsFlowOnFirstValuationDate(t *testing.T) {
	valuations := []ValuationView{
		{ValueDate: "2020-01-01", ValueCents: 100_00},
		{ValueDate: "2021-01-01", ValueCents: 120_00},
	}
	flows := []CashFlowView{
		{FlowDate: "2020-01-01", Direction: domain.LedgerFlowIn, AmountCents: 100_00},
	}
	// 首笔流水与首条估值同日：不能再补虚拟期初本金，否则会重复计算。
	ratio, _ := computeReturnsMetrics(valuations, flows)
	if ratio == nil || math.Abs(*ratio-0.2) > 1e-6 {
		t.Fatalf("ratio = %v, want 0.2", ratio)
	}
}

func TestComputeReturnsMetricsInsufficientData(t *testing.T) {
	if ratio, annualized := computeReturnsMetrics([]ValuationView{{ValueDate: "2020-01-01", ValueCents: 100}}, nil); ratio != nil || annualized != nil {
		t.Fatalf("single valuation must not produce metrics: %v %v", ratio, annualized)
	}
	same := []ValuationView{
		{ValueDate: "2020-01-01", ValueCents: 100},
		{ValueDate: "2020-01-01", ValueCents: 120},
	}
	if ratio, _ := computeReturnsMetrics(same, nil); ratio != nil {
		t.Fatalf("zero-day span must not produce metrics: %v", ratio)
	}
}

func TestAnnualizeGuards(t *testing.T) {
	if got := annualize(-2, 365); got != nil {
		t.Fatalf("negative base must return nil, got %v", *got)
	}
	if got := annualize(0.1, 0); got != nil {
		t.Fatalf("zero days must return nil, got %v", *got)
	}
}
