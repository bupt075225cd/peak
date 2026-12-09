package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

func TestIncomeRoutes(t *testing.T) {
	e := setup(t)
	e.consent(t, 3)

	post := func(body map[string]any) map[string]any {
		w, resp := e.call(t, http.MethodPost, "/api/ledger/income/entries", 3, "", body)
		if w.Code != http.StatusOK {
			t.Fatalf("create income: %d %s", w.Code, w.Body.String())
		}
		var view map[string]any
		if err := json.Unmarshal(resp.Data, &view); err != nil {
			t.Fatalf("decode view: %v", err)
		}
		return view
	}

	salary := post(map[string]any{
		"occur_date": "2026-01-05", "direction": "income", "category": "fixed_income",
		"sub_type": "salary", "amount_cents": 1_000_000, "note": "月薪",
	})
	post(map[string]any{
		"occur_date": "2026-01-20", "direction": "expense", "category": "fixed_expense",
		"sub_type": "mortgage", "amount_cents": 300_000,
	})
	post(map[string]any{
		"occur_date": "2026-02-01", "direction": "income", "category": "fixed_income",
		"sub_type": "interest", "amount_cents": 20_000,
	})

	w, resp := e.call(t, http.MethodGet, "/api/ledger/income?year=2026", 3, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("summary: %d %s", w.Code, w.Body.String())
	}
	var summary struct {
		Year               string   `json:"year"`
		TotalIncomeCents   int64    `json:"total_income_cents"`
		FixedExpenseCents  int64    `json:"fixed_expense_cents"`
		PassiveIncomeCents int64    `json:"passive_income_cents"`
		FixedExpenseRatio  *float64 `json:"fixed_expense_ratio"`
		SurplusRatio       *float64 `json:"surplus_ratio"`
		FinancialFreedom   *float64 `json:"financial_freedom"`
		EntryCount         int      `json:"entry_count"`
		Entries            []struct {
			ID           uint64 `json:"id"`
			SubType      string `json:"sub_type"`
			CategoryName string `json:"category_label"`
			Version      uint32 `json:"version"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(resp.Data, &summary); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	if summary.Year != "2026" || summary.EntryCount != 3 || summary.TotalIncomeCents != 1_020_000 ||
		summary.FixedExpenseCents != 300_000 || summary.PassiveIncomeCents != 20_000 {
		t.Fatalf("summary = %+v", summary)
	}
	if summary.FixedExpenseRatio == nil || summary.SurplusRatio == nil || summary.FinancialFreedom == nil {
		t.Fatalf("ratios missing: %+v", summary)
	}

	id := uint64(salary["id"].(float64))
	w, resp = e.call(t, http.MethodPut, "/api/ledger/income/entries/"+strconv.FormatUint(id, 10), 3, "", map[string]any{
		"occur_date": "2026-01-06", "direction": "income", "category": "fixed_income",
		"sub_type": "salary", "amount_cents": 1_100_000, "version": 1,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update: %d %s", w.Code, w.Body.String())
	}
	var updated struct {
		AmountCents int64  `json:"amount_cents"`
		Version     uint32 `json:"version"`
		OccurDate   string `json:"occur_date"`
	}
	if err := json.Unmarshal(resp.Data, &updated); err != nil {
		t.Fatalf("decode updated: %v", err)
	}
	if updated.AmountCents != 1_100_000 || updated.Version != 2 || updated.OccurDate != "2026-01-06" {
		t.Fatalf("updated = %+v", updated)
	}

	w, _ = e.call(t, http.MethodPut, "/api/ledger/income/entries/"+strconv.FormatUint(id, 10), 3, "", map[string]any{
		"occur_date": "2026-01-06", "category": "fixed_income", "sub_type": "salary",
		"amount_cents": 1_100_000, "version": 1,
	})
	if w.Code != http.StatusConflict {
		t.Fatalf("stale update = %d, want 409", w.Code)
	}

	w, _ = e.call(t, http.MethodDelete, "/api/ledger/income/entries/"+strconv.FormatUint(id, 10), 3, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete = %d %s", w.Code, w.Body.String())
	}

	w, _ = e.call(t, http.MethodGet, "/api/ledger/income?year=2026", 3, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("summary after delete: %d", w.Code)
	}

	// 参数错误与不存在。
	w, _ = e.call(t, http.MethodPost, "/api/ledger/income/entries", 3, "", map[string]any{"occur_date": "bad"})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid create = %d, want 400", w.Code)
	}
	w, _ = e.call(t, http.MethodDelete, "/api/ledger/income/entries/999999", 3, "", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("delete missing = %d, want 404", w.Code)
	}
	w, _ = e.call(t, http.MethodDelete, "/api/ledger/income/entries/abc", 3, "", nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad id = %d, want 400", w.Code)
	}
	w, _ = e.call(t, http.MethodGet, "/api/ledger/income?year=2026", 4, "", nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("summary without consent = %d, want 403", w.Code)
	}
}
