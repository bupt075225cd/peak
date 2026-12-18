package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

func TestInsurancePolicyEndpoints(t *testing.T) {
	e := setup(t)

	// 未同意前拒绝读写。
	w, _ := e.call(t, http.MethodGet, "/api/ledger/insurance/policies", 21, "", nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("list before consent = %d, want 403", w.Code)
	}
	e.consent(t, 21)

	w, resp := e.call(t, http.MethodGet, "/api/ledger/insurance/policies", 21, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("empty list = %d %s", w.Code, w.Body.String())
	}
	var list struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(resp.Data, &list); err != nil || len(list.Items) != 0 {
		t.Fatalf("empty list payload = %s, %v", resp.Data, err)
	}

	// 创建成员与保单。
	w, resp = e.call(t, http.MethodPost, "/api/ledger/members", 21, "", map[string]string{"name": "干锅"})
	if w.Code != http.StatusOK {
		t.Fatalf("create member = %d %s", w.Code, w.Body.String())
	}
	var member struct {
		ID uint64 `json:"id"`
	}
	if err := json.Unmarshal(resp.Data, &member); err != nil {
		t.Fatalf("member payload: %v", err)
	}

	body := map[string]any{
		"name": "百万医疗险", "company": "平安保险", "member_id": member.ID,
		"category": "medical", "frequency": "monthly", "amount_cents": 10_000, "coverage_cents": 500_000,
	}
	w, resp = e.call(t, http.MethodPost, "/api/ledger/insurance/policies", 21, "", body)
	if w.Code != http.StatusOK {
		t.Fatalf("create policy = %d %s", w.Code, w.Body.String())
	}
	var policy struct {
		ID                 uint64  `json:"id"`
		Name               string  `json:"name"`
		Company            string  `json:"company"`
		MemberID           *uint64 `json:"member_id"`
		InsuredName        string  `json:"insured_name"`
		CategoryLabel      string  `json:"category_label"`
		FrequencyLabel     string  `json:"frequency_label"`
		AnnualPremiumCents int64   `json:"annual_premium_cents"`
		CoverageCents      int64   `json:"coverage_cents"`
		Version            uint32  `json:"version"`
	}
	if err := json.Unmarshal(resp.Data, &policy); err != nil {
		t.Fatalf("policy payload: %v", err)
	}
	if policy.ID == 0 || policy.Name != "百万医疗险" || policy.Company != "平安保险" ||
		policy.MemberID == nil || *policy.MemberID != member.ID || policy.InsuredName != "干锅" ||
		policy.CategoryLabel != "医疗" || policy.FrequencyLabel != "月度缴费" ||
		policy.AnnualPremiumCents != 120_000 || policy.CoverageCents != 500_000 || policy.Version != 1 {
		t.Fatalf("created policy = %+v", policy)
	}

	// 列表与汇总均返回保单信息。
	w, resp = e.call(t, http.MethodGet, "/api/ledger/insurance/policies", 21, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list = %d %s", w.Code, w.Body.String())
	}
	var listed struct {
		Items []struct {
			ID   uint64 `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.Data, &listed); err != nil || len(listed.Items) != 1 ||
		listed.Items[0].ID != policy.ID || listed.Items[0].Name != "百万医疗险" {
		t.Fatalf("listed = %+v, %v", listed, err)
	}

	w, resp = e.call(t, http.MethodGet, "/api/ledger/summary", 21, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("summary = %d %s", w.Code, w.Body.String())
	}
	var summary struct {
		InsurancePolicyCount        int   `json:"insurance_policy_count"`
		InsuranceAnnualPremiumCents int64 `json:"insurance_annual_premium_cents"`
		MoneyBuckets                []struct {
			Key         string `json:"key"`
			AmountCents int64  `json:"amount_cents"`
			Count       int    `json:"count"`
		} `json:"money_buckets"`
	}
	if err := json.Unmarshal(resp.Data, &summary); err != nil {
		t.Fatalf("summary payload: %v", err)
	}
	if summary.InsurancePolicyCount != 1 || summary.InsuranceAnnualPremiumCents != 120_000 {
		t.Fatalf("summary insurance = %+v", summary)
	}
	foundBucket := false
	for _, b := range summary.MoneyBuckets {
		if b.Key == "insurance" {
			foundBucket = true
			if b.AmountCents != 120_000 || b.Count != 1 {
				t.Fatalf("insurance bucket = %+v", b)
			}
		}
	}
	if !foundBucket {
		t.Fatal("insurance bucket missing")
	}

	// 校验失败与版本冲突。
	w, _ = e.call(t, http.MethodPost, "/api/ledger/insurance/policies", 21, "", map[string]any{
		"name": "x", "company": "y", "category": "bad", "amount_cents": 1,
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid create = %d, want 400", w.Code)
	}
	updateBody := map[string]any{
		"name": "重疾险", "company": "中国人寿", "member_id": nil,
		"category": "critical", "frequency": "yearly", "amount_cents": 50_000,
		"coverage_cents": 300_000, "version": 1,
	}
	path := "/api/ledger/insurance/policies/" + strconv.FormatUint(policy.ID, 10)
	w, _ = e.call(t, http.MethodPut, path, 21, "", updateBody)
	if w.Code != http.StatusOK {
		t.Fatalf("update = %d %s", w.Code, w.Body.String())
	}
	w, resp = e.call(t, http.MethodPut, path, 21, "", updateBody)
	if w.Code != http.StatusConflict || resp.Code != 1005 {
		t.Fatalf("stale update = %d/%d, want 409/1005", w.Code, resp.Code)
	}

	// 跨用户不可见、不可改、不可删。
	e.consent(t, 22)
	w, _ = e.call(t, http.MethodPut, path, 22, "", updateBody)
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-user update = %d, want 404", w.Code)
	}
	w, _ = e.call(t, http.MethodDelete, path, 22, "", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-user delete = %d, want 404", w.Code)
	}

	// 非法 ID 与非法 JSON。
	w, _ = e.call(t, http.MethodPut, "/api/ledger/insurance/policies/abc", 21, "", updateBody)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad id update = %d, want 400", w.Code)
	}
	w, _ = e.call(t, http.MethodPost, "/api/ledger/insurance/policies", 21, "", "not-json")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad json create = %d, want 400", w.Code)
	}

	w, _ = e.call(t, http.MethodDelete, path, 21, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete = %d %s", w.Code, w.Body.String())
	}
	w, _ = e.call(t, http.MethodDelete, path, 21, "", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("delete missing = %d, want 404", w.Code)
	}
}
