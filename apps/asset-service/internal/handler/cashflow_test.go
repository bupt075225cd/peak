package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"peak/libs/domain"
)

// cashflowItem 接口返回的预算项。
type cashflowRespItem struct {
	ID              uint64 `json:"id"`
	Direction       string `json:"direction"`
	Kind            string `json:"kind"`
	KindLabel       string `json:"kind_label"`
	Icon            string `json:"icon"`
	Name            string `json:"name"`
	AnnualCents     int64  `json:"annual_cents"`
	FrequencyLabel  string `json:"frequency_label"`
	ExpenseType     string `json:"expense_type"`
	IsPassive       bool   `json:"is_passive"`
	SortOrder       int    `json:"sort_order"`
	Version         uint32 `json:"version"`
	ExpenseTypeText string `json:"expense_type_label"`
}

type cashflowRespMonth struct {
	Month              string `json:"month"`
	PlannedIncomeCents int64  `json:"planned_income_cents"`
	ActualIncomeCents  int64  `json:"actual_income_cents"`
	ActualExpenseCents int64  `json:"actual_expense_cents"`
	Recorded           bool   `json:"recorded"`
}

type cashflowRespEntry struct {
	ID          uint64 `json:"id"`
	ItemID      uint64 `json:"item_id"`
	Direction   string `json:"direction"`
	Month       string `json:"month"`
	AmountCents int64  `json:"amount_cents"`
	Note        string `json:"note"`
	Version     uint32 `json:"version"`
}

type cashflowRespSummary struct {
	Year    string              `json:"year"`
	Items   []cashflowRespItem  `json:"items"`
	Planned cashflowPlanned     `json:"planned"`
	Months  []cashflowRespMonth `json:"months"`
	Entries []cashflowRespEntry `json:"entries"`
}

type cashflowPlanned struct {
	IncomeCents        int64    `json:"income_cents"`
	ExpenseCents       int64    `json:"expense_cents"`
	BalanceCents       int64    `json:"balance_cents"`
	BalanceRate        *float64 `json:"balance_rate"`
	PassiveIncomeCents int64    `json:"passive_income_cents"`
	StableExpenseCents int64    `json:"stable_expense_cents"`
	FinancialFreedom   *float64 `json:"financial_freedom"`
}

func (e *env) createCashflowItem(t *testing.T, uid uint64, body map[string]any) cashflowRespItem {
	t.Helper()
	w, resp := e.call(t, http.MethodPost, "/api/ledger/cashflow/items", uid, "", body)
	if w.Code != http.StatusOK {
		t.Fatalf("create cashflow item: %d %s", w.Code, w.Body.String())
	}
	var item cashflowRespItem
	if err := json.Unmarshal(resp.Data, &item); err != nil {
		t.Fatalf("decode cashflow item: %v", err)
	}
	return item
}

func (e *env) cashflowSummary(t *testing.T, uid uint64, year string) (*cashflowRespSummary, cashflowPlanned) {
	t.Helper()
	path := "/api/ledger/cashflow"
	if year != "" {
		path += "?year=" + year
	}
	w, resp := e.call(t, http.MethodGet, path, uid, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("cashflow summary: %d %s", w.Code, w.Body.String())
	}
	var summary cashflowRespSummary
	if err := json.Unmarshal(resp.Data, &summary); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	return &summary, summary.Planned
}

// cashflowEntriesOf 过滤某项目某月的追踪记录（含自动补齐与手工记录）。
func cashflowEntriesOf(summary *cashflowRespSummary, itemID uint64, month string) []cashflowRespEntry {
	out := make([]cashflowRespEntry, 0, 2)
	for _, entry := range summary.Entries {
		if entry.ItemID == itemID && entry.Month == month {
			out = append(out, entry)
		}
	}
	return out
}

func TestCashflowMetaExposesTaxonomy(t *testing.T) {
	e := setup(t)
	e.consent(t, 1)

	w, resp := e.call(t, http.MethodGet, "/api/ledger/meta", 1, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("meta = %d %s", w.Code, w.Body.String())
	}
	var meta struct {
		Cashflow *struct {
			Frequencies  []struct{ Key string } `json:"frequencies"`
			IncomeKinds  []struct{ Key string } `json:"income_kinds"`
			ExpenseKinds []struct{ Key string } `json:"expense_kinds"`
			ExpenseTypes []struct{ Key string } `json:"expense_types"`
		} `json:"cashflow"`
	}
	if err := json.Unmarshal(resp.Data, &meta); err != nil {
		t.Fatalf("decode meta: %v", err)
	}
	if meta.Cashflow == nil || len(meta.Cashflow.ExpenseKinds) != 11 ||
		len(meta.Cashflow.ExpenseTypes) != 3 {
		t.Fatalf("cashflow meta = %+v", meta.Cashflow)
	}
}

func TestCashflowItemLifecycle(t *testing.T) {
	e := setup(t)
	e.consent(t, 1)
	year := time.Now().Format("2006")

	salary := e.createCashflowItem(t, 1, map[string]any{
		"direction": domain.CashflowDirectionIncome, "kind": domain.CashflowKindSalary,
		"name": "工资酬劳", "amount_cents": 2_400_000, "frequency": domain.CashflowFrequencyYearly,
	})
	if salary.KindLabel != "工资酬劳" || salary.Icon == "" || salary.FrequencyLabel != "每年" ||
		salary.AnnualCents != 2_400_000 || salary.Version != 1 {
		t.Fatalf("salary = %+v", salary)
	}
	mortgage := e.createCashflowItem(t, 1, map[string]any{
		"direction": domain.CashflowDirectionExpense, "kind": domain.CashflowKindMortgage,
		"name": "房贷", "amount_cents": 500_000, "frequency": domain.CashflowFrequencyMonthly,
		"expense_type": domain.CashflowExpenseTypeStable,
	})
	if mortgage.ExpenseTypeText != "固定支出" || mortgage.AnnualCents != 6_000_000 {
		t.Fatalf("mortgage = %+v", mortgage)
	}
	rent := e.createCashflowItem(t, 1, map[string]any{
		"direction": domain.CashflowDirectionIncome, "kind": domain.CashflowKindCustomIncome,
		"name": "利息", "amount_cents": 100_000, "frequency": domain.CashflowFrequencyMonthly,
		"is_passive": true,
	})

	summary, planned := e.cashflowSummary(t, 1, year)
	if len(summary.Items) != 3 || len(summary.Months) != 12 {
		t.Fatalf("summary items/months = %d/%d", len(summary.Items), len(summary.Months))
	}
	// 收入 2,400,000 + 1,200,000 = 3,600,000；支出 6,000,000。
	if planned.IncomeCents != 3_600_000 || planned.ExpenseCents != 6_000_000 ||
		planned.BalanceCents != -2_400_000 {
		t.Fatalf("planned = %+v", planned)
	}
	if planned.PassiveIncomeCents != 1_200_000 || planned.StableExpenseCents != 6_000_000 ||
		planned.FinancialFreedom == nil || *planned.FinancialFreedom != 0.2 {
		t.Fatalf("derived = %+v", planned)
	}
	if summary.Months[0].PlannedIncomeCents != 300_000 {
		t.Fatalf("month planned income = %d", summary.Months[0].PlannedIncomeCents)
	}

	// 更新：改名、改金额，版本递增。
	w, resp := e.call(t, http.MethodPut, "/api/ledger/cashflow/items/"+strconv.FormatUint(mortgage.ID, 10), 1, "", map[string]any{
		"direction": domain.CashflowDirectionExpense, "kind": domain.CashflowKindMortgage,
		"name": "房贷（新）", "amount_cents": 600_000, "frequency": domain.CashflowFrequencyMonthly,
		"expense_type": domain.CashflowExpenseTypeStable, "version": mortgage.Version,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update = %d %s", w.Code, w.Body.String())
	}
	var updated cashflowRespItem
	if err := json.Unmarshal(resp.Data, &updated); err != nil {
		t.Fatalf("decode updated: %v", err)
	}
	if updated.Name != "房贷（新）" || updated.Version != 2 || updated.AnnualCents != 7_200_000 {
		t.Fatalf("updated = %+v", updated)
	}
	// 旧版本再提交应冲突。
	w, resp = e.call(t, http.MethodPut, "/api/ledger/cashflow/items/"+strconv.FormatUint(mortgage.ID, 10), 1, "", map[string]any{
		"direction": domain.CashflowDirectionExpense, "kind": domain.CashflowKindMortgage,
		"name": "过期", "amount_cents": 1, "frequency": domain.CashflowFrequencyMonthly,
		"expense_type": domain.CashflowExpenseTypeStable, "version": 1,
	})
	if w.Code != http.StatusConflict || resp.Code != 1005 {
		t.Fatalf("stale update = %d/%d", w.Code, resp.Code)
	}

	// 排序：支出项排到最前。
	w, _ = e.call(t, http.MethodPut, "/api/ledger/cashflow/order", 1, "", map[string]any{"ids": []uint64{mortgage.ID, salary.ID, rent.ID}})
	if w.Code != http.StatusOK {
		t.Fatalf("reorder = %d %s", w.Code, w.Body.String())
	}
	summary, _ = e.cashflowSummary(t, 1, year)
	if summary.Items[0].ID != mortgage.ID || summary.Items[0].SortOrder != 0 {
		t.Fatalf("reorder result = %+v", summary.Items)
	}
	// 非法排序列表。
	w, _ = e.call(t, http.MethodPut, "/api/ledger/cashflow/order", 1, "", map[string]any{"ids": []uint64{}})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("empty reorder = %d", w.Code)
	}

	// 删除后不再计入。
	w, _ = e.call(t, http.MethodDelete, "/api/ledger/cashflow/items/"+strconv.FormatUint(salary.ID, 10), 1, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete = %d %s", w.Code, w.Body.String())
	}
	summary, planned = e.cashflowSummary(t, 1, year)
	if len(summary.Items) != 2 || planned.IncomeCents != 1_200_000 {
		t.Fatalf("after delete = %+v %+v", summary.Items, planned)
	}
}

func TestCashflowTrackingEntries(t *testing.T) {
	e := setup(t)
	e.consent(t, 1)
	month := time.Now().Format("2006-01")
	year := time.Now().Format("2006")

	income := e.createCashflowItem(t, 1, map[string]any{
		"direction": domain.CashflowDirectionIncome, "kind": domain.CashflowKindSalary,
		"name": "工资", "amount_cents": 100_000, "frequency": domain.CashflowFrequencyMonthly,
	})
	expense := e.createCashflowItem(t, 1, map[string]any{
		"direction": domain.CashflowDirectionExpense, "kind": domain.CashflowKindMortgage,
		"name": "房贷", "amount_cents": 50_000, "frequency": domain.CashflowFrequencyMonthly,
		"expense_type": domain.CashflowExpenseTypeStable,
	})

	// 收入追踪：一次保存整月各收入项目。
	w, resp := e.call(t, http.MethodPut, "/api/ledger/cashflow/months/"+month+"/income", 1, "", map[string]any{
		"items": []map[string]any{{"item_id": income.ID, "amount_cents": 120_000}},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("save income = %d %s", w.Code, w.Body.String())
	}
	var saved struct {
		Entries []struct {
			ItemID      uint64 `json:"item_id"`
			AmountCents int64  `json:"amount_cents"`
			Version     uint32 `json:"version"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(resp.Data, &saved); err != nil || len(saved.Entries) != 1 ||
		saved.Entries[0].ItemID != income.ID || saved.Entries[0].AmountCents != 120_000 {
		t.Fatalf("saved income = %+v, %v", saved, err)
	}

	summary, _ := e.cashflowSummary(t, 1, year)
	monthView := findCashflowMonth(t, summary, month)
	if !monthView.Recorded || monthView.ActualIncomeCents != 120_000 {
		t.Fatalf("month view = %+v", monthView)
	}
	manualIncome := cashflowEntriesOf(summary, income.ID, month)
	if len(manualIncome) != 1 || manualIncome[0].Direction != domain.CashflowDirectionIncome ||
		manualIncome[0].AmountCents != 120_000 || manualIncome[0].Note != "" {
		t.Fatalf("manual income entry = %+v", manualIncome)
	}
	// 今年已过月份按每期预算自动补齐，当前月保留手工记录。
	if month != year+"-01" {
		jan := cashflowEntriesOf(summary, income.ID, year+"-01")
		if len(jan) != 1 || jan[0].AmountCents != 100_000 || jan[0].Note != "自动生成" {
			t.Fatalf("auto income entry = %+v", jan)
		}
	}

	// 金额改为 0 按 0 元保留该项目该月记录，不再回退到预算。
	w, _ = e.call(t, http.MethodPut, "/api/ledger/cashflow/months/"+month+"/income", 1, "", map[string]any{
		"items": []map[string]any{{"item_id": income.ID, "amount_cents": 0}},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("zero income = %d %s", w.Code, w.Body.String())
	}
	summary, _ = e.cashflowSummary(t, 1, year)
	clearedMonth := findCashflowMonth(t, summary, month)
	clearedEntries := cashflowEntriesOf(summary, income.ID, month)
	if len(clearedEntries) != 1 || clearedEntries[0].AmountCents != 0 || clearedEntries[0].Note != "" ||
		!clearedMonth.Recorded || clearedMonth.ActualIncomeCents != 0 {
		t.Fatalf("after zero = %+v %+v", clearedEntries, clearedMonth)
	}

	// 支出追踪：同一项目同月可分多笔记录。
	w, resp = e.call(t, http.MethodPost, "/api/ledger/cashflow/items/"+strconv.FormatUint(expense.ID, 10)+"/entries", 1, "", map[string]any{
		"month": month, "amount_cents": 30_000, "note": "首笔",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create entry = %d %s", w.Code, w.Body.String())
	}
	var first struct {
		ID          uint64 `json:"id"`
		ItemID      uint64 `json:"item_id"`
		AmountCents int64  `json:"amount_cents"`
		Note        string `json:"note"`
		Version     uint32 `json:"version"`
	}
	if err := json.Unmarshal(resp.Data, &first); err != nil || first.ItemID != expense.ID ||
		first.AmountCents != 30_000 || first.Note != "首笔" || first.Version != 1 {
		t.Fatalf("first entry = %+v, %v", first, err)
	}
	w, resp = e.call(t, http.MethodPost, "/api/ledger/cashflow/items/"+strconv.FormatUint(expense.ID, 10)+"/entries", 1, "", map[string]any{
		"month": month, "amount_cents": 20_000,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("second entry = %d %s", w.Code, w.Body.String())
	}
	var second struct {
		ID uint64 `json:"id"`
	}
	if err := json.Unmarshal(resp.Data, &second); err != nil {
		t.Fatalf("decode second: %v", err)
	}

	summary, _ = e.cashflowSummary(t, 1, year)
	// 自动补齐的 5 万 + 本月两笔手工支出。
	if entries := cashflowEntriesOf(summary, expense.ID, month); len(entries) != 3 ||
		findCashflowMonth(t, summary, month).ActualExpenseCents != 100_000 {
		t.Fatalf("expense summary = %+v", entries)
	}

	// 修正金额与备注。
	w, resp = e.call(t, http.MethodPut, "/api/ledger/cashflow/entries/"+strconv.FormatUint(first.ID, 10), 1, "", map[string]any{
		"month": month, "amount_cents": 40_000, "note": "改后", "version": first.Version,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update entry = %d %s", w.Code, w.Body.String())
	}
	var updated struct {
		AmountCents int64  `json:"amount_cents"`
		Note        string `json:"note"`
		Version     uint32 `json:"version"`
	}
	if err := json.Unmarshal(resp.Data, &updated); err != nil ||
		updated.AmountCents != 40_000 || updated.Note != "改后" || updated.Version != first.Version+1 {
		t.Fatalf("updated = %+v, %v", updated, err)
	}
	// 旧版本再写冲突。
	w, resp = e.call(t, http.MethodPut, "/api/ledger/cashflow/entries/"+strconv.FormatUint(first.ID, 10), 1, "", map[string]any{
		"month": month, "amount_cents": 1, "version": first.Version,
	})
	if w.Code != http.StatusConflict || resp.Code != 1005 {
		t.Fatalf("stale entry = %d/%d", w.Code, resp.Code)
	}

	// 删除第二笔后月支出回落。
	w, _ = e.call(t, http.MethodDelete, "/api/ledger/cashflow/entries/"+strconv.FormatUint(second.ID, 10), 1, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete entry = %d %s", w.Code, w.Body.String())
	}
	summary, _ = e.cashflowSummary(t, 1, year)
	// 自动补齐的 5 万 + 改后的 4 万。
	if entries := cashflowEntriesOf(summary, expense.ID, month); len(entries) != 2 ||
		findCashflowMonth(t, summary, month).ActualExpenseCents != 90_000 {
		t.Fatalf("after delete = %+v", entries)
	}

	// 未来月份、非法月份、含直接标识的备注、缺失项目均拒绝。
	future := time.Now().AddDate(0, 1, 0).Format("2006-01")
	w, resp = e.call(t, http.MethodPut, "/api/ledger/cashflow/months/"+future+"/income", 1, "", map[string]any{
		"items": []map[string]any{{"item_id": income.ID, "amount_cents": 100}},
	})
	if w.Code != http.StatusBadRequest || resp.Code != 1001 {
		t.Fatalf("future month = %d/%d", w.Code, resp.Code)
	}
	w, _ = e.call(t, http.MethodPut, "/api/ledger/cashflow/months/"+year+"-1/income", 1, "", map[string]any{
		"items": []map[string]any{{"item_id": income.ID, "amount_cents": 100}},
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad month = %d", w.Code)
	}
	w, _ = e.call(t, http.MethodPost, "/api/ledger/cashflow/items/"+strconv.FormatUint(expense.ID, 10)+"/entries", 1, "", map[string]any{
		"month": month, "amount_cents": 100, "note": "联系 13800001234",
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("identifier note = %d", w.Code)
	}
	w, resp = e.call(t, http.MethodPost, "/api/ledger/cashflow/items/999999/entries", 1, "", map[string]any{
		"month": month, "amount_cents": 100,
	})
	if w.Code != http.StatusNotFound || resp.Code != 1004 {
		t.Fatalf("missing item entry = %d/%d", w.Code, resp.Code)
	}
	w, resp = e.call(t, http.MethodDelete, "/api/ledger/cashflow/entries/999999", 1, "", nil)
	if w.Code != http.StatusNotFound || resp.Code != 1004 {
		t.Fatalf("missing entry delete = %d/%d", w.Code, resp.Code)
	}
}

func TestCashflowSaveExpenseMonth(t *testing.T) {
	e := setup(t)
	e.consent(t, 1)
	month := time.Now().Format("2006-01")
	year := time.Now().Format("2006")

	income := e.createCashflowItem(t, 1, map[string]any{
		"direction": domain.CashflowDirectionIncome, "kind": domain.CashflowKindSalary,
		"name": "工资", "amount_cents": 100_000, "frequency": domain.CashflowFrequencyMonthly,
	})
	expense := e.createCashflowItem(t, 1, map[string]any{
		"direction": domain.CashflowDirectionExpense, "kind": domain.CashflowKindMortgage,
		"name": "房贷", "amount_cents": 50_000, "frequency": domain.CashflowFrequencyMonthly,
		"expense_type": domain.CashflowExpenseTypeStable,
	})

	w, resp := e.call(t, http.MethodPut, "/api/ledger/cashflow/months/"+month+"/expense", 1, "", map[string]any{
		"items": []map[string]any{{"item_id": expense.ID, "amount_cents": 70_000}},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("save expense = %d %s", w.Code, w.Body.String())
	}
	var saved struct {
		Entries []struct {
			ItemID      uint64 `json:"item_id"`
			Direction   string `json:"direction"`
			AmountCents int64  `json:"amount_cents"`
			Note        string `json:"note"`
			Version     uint32 `json:"version"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(resp.Data, &saved); err != nil || len(saved.Entries) != 1 ||
		saved.Entries[0].ItemID != expense.ID || saved.Entries[0].Direction != domain.CashflowDirectionExpense ||
		saved.Entries[0].AmountCents != 70_000 || saved.Entries[0].Note != "" {
		t.Fatalf("saved expense = %+v, %v", saved, err)
	}
	summary, _ := e.cashflowSummary(t, 1, year)
	monthView := findCashflowMonth(t, summary, month)
	if !monthView.Recorded || monthView.ActualExpenseCents != 70_000 {
		t.Fatalf("month view = %+v", monthView)
	}
	entries := cashflowEntriesOf(summary, expense.ID, month)
	if len(entries) != 1 || entries[0].AmountCents != 70_000 || entries[0].Note != "" {
		t.Fatalf("expense entries = %+v", entries)
	}

	// 金额改为 0 按 0 元保留。
	w, _ = e.call(t, http.MethodPut, "/api/ledger/cashflow/months/"+month+"/expense", 1, "", map[string]any{
		"items": []map[string]any{{"item_id": expense.ID, "amount_cents": 0}},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("zero expense = %d %s", w.Code, w.Body.String())
	}
	summary, _ = e.cashflowSummary(t, 1, year)
	monthView = findCashflowMonth(t, summary, month)
	entries = cashflowEntriesOf(summary, expense.ID, month)
	if len(entries) != 1 || entries[0].AmountCents != 0 || !monthView.Recorded || monthView.ActualExpenseCents != 0 {
		t.Fatalf("after zero = %+v %+v", entries, monthView)
	}

	// 收入项目不能通过支出整月保存；非法月份拒绝。
	w, resp = e.call(t, http.MethodPut, "/api/ledger/cashflow/months/"+month+"/expense", 1, "", map[string]any{
		"items": []map[string]any{{"item_id": income.ID, "amount_cents": 100}},
	})
	if w.Code != http.StatusBadRequest || resp.Code != 1001 {
		t.Fatalf("income item in expense save = %d/%d", w.Code, resp.Code)
	}
	w, _ = e.call(t, http.MethodPut, "/api/ledger/cashflow/months/"+year+"-1/expense", 1, "", map[string]any{
		"items": []map[string]any{{"item_id": expense.ID, "amount_cents": 100}},
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad month = %d", w.Code)
	}
}

// findCashflowMonth 取汇总里指定月份的行。
func findCashflowMonth(t *testing.T, summary *cashflowRespSummary, month string) *cashflowRespMonth {
	t.Helper()
	for i := range summary.Months {
		if summary.Months[i].Month == month {
			return &summary.Months[i]
		}
	}
	t.Fatalf("month %s missing", month)
	return nil
}

func TestCashflowRequiresConsent(t *testing.T) {
	e := setup(t)
	w, resp := e.call(t, http.MethodGet, "/api/ledger/cashflow", 1, "", nil)
	if w.Code != http.StatusForbidden || resp.Code != 1003 {
		t.Fatalf("summary without consent = %d/%d", w.Code, resp.Code)
	}
	w, resp = e.call(t, http.MethodPost, "/api/ledger/cashflow/items", 1, "", map[string]any{
		"direction": domain.CashflowDirectionIncome, "kind": domain.CashflowKindSalary,
		"name": "工资", "amount_cents": 100, "frequency": domain.CashflowFrequencyMonthly,
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("create without consent = %d/%d", w.Code, resp.Code)
	}
}

func TestCashflowRejectsBadPayload(t *testing.T) {
	e := setup(t)
	e.consent(t, 1)

	w, resp := e.call(t, http.MethodPost, "/api/ledger/cashflow/items", 1, "", map[string]any{
		"direction": domain.CashflowDirectionExpense, "kind": domain.CashflowKindSalary,
		"name": "错配", "amount_cents": 100, "frequency": domain.CashflowFrequencyMonthly,
	})
	if w.Code != http.StatusBadRequest || resp.Code != 1001 {
		t.Fatalf("mismatched kind = %d/%d", w.Code, resp.Code)
	}
	w, _ = e.call(t, http.MethodPut, "/api/ledger/cashflow/items/999999", 1, "", map[string]any{
		"direction": domain.CashflowDirectionExpense, "kind": domain.CashflowKindMortgage,
		"name": "缺失", "amount_cents": 100, "frequency": domain.CashflowFrequencyMonthly,
		"expense_type": domain.CashflowExpenseTypeStable,
	})
	if w.Code != http.StatusNotFound {
		t.Fatalf("update missing = %d", w.Code)
	}
	w, _ = e.call(t, http.MethodDelete, "/api/ledger/cashflow/items/abc", 1, "", nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad id = %d", w.Code)
	}
}

func TestCashflowBudgetYearIsolation(t *testing.T) {
	e := setup(t)
	e.consent(t, 1)
	currentYear := time.Now().Format("2006")
	nextYear := strconv.Itoa(time.Now().Year() + 1)

	current := e.createCashflowItem(t, 1, map[string]any{
		"year":      currentYear,
		"direction": domain.CashflowDirectionIncome, "kind": domain.CashflowKindSalary,
		"name": "今年工资", "amount_cents": 100_000, "frequency": domain.CashflowFrequencyMonthly,
	})
	next := e.createCashflowItem(t, 1, map[string]any{
		"year":      nextYear,
		"direction": domain.CashflowDirectionIncome, "kind": domain.CashflowKindSalary,
		"name": "明年工资", "amount_cents": 200_000, "frequency": domain.CashflowFrequencyMonthly,
	})

	sumCurrent, planned := e.cashflowSummary(t, 1, currentYear)
	if len(sumCurrent.Items) != 1 || sumCurrent.Items[0].ID != current.ID || planned.IncomeCents != 1_200_000 {
		t.Fatalf("current year summary = %+v %+v", sumCurrent.Items, planned)
	}
	sumNext, planned := e.cashflowSummary(t, 1, nextYear)
	if len(sumNext.Items) != 1 || sumNext.Items[0].ID != next.ID || planned.IncomeCents != 2_400_000 {
		t.Fatalf("next year summary = %+v %+v", sumNext.Items, planned)
	}
	// 未配置预算的年度返回空预算，而不是复用其他年度。
	sumBefore, planned := e.cashflowSummary(t, 1, strconv.Itoa(time.Now().Year()-1))
	if len(sumBefore.Items) != 0 || planned.IncomeCents != 0 || planned.ExpenseCents != 0 {
		t.Fatalf("empty year summary = %+v %+v", sumBefore.Items, planned)
	}

	w, resp := e.call(t, http.MethodPost, "/api/ledger/cashflow/items", 1, "", map[string]any{
		"year": "1999", "direction": domain.CashflowDirectionIncome, "kind": domain.CashflowKindSalary,
		"name": "越界", "amount_cents": 100, "frequency": domain.CashflowFrequencyMonthly,
	})
	if w.Code != http.StatusBadRequest || resp.Code != 1001 {
		t.Fatalf("invalid year = %d/%d", w.Code, resp.Code)
	}
}
