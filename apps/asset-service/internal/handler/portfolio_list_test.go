package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

// TestPortfolioListingEndpoints 覆盖资产/交易/现金/现金调整的读取与删除入口，
// 以及绑定失败、非法 ID、重复删除等错误分支。
func TestPortfolioListingEndpoints(t *testing.T) {
	e := setup(t)
	const uid = 31
	e.consent(t, uid)

	// 资产库：空列表 → 新增 → 列表 → 改别名。
	w, resp := e.call(t, http.MethodGet, "/api/ledger/portfolio/assets", uid, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list assets: %d %s", w.Code, w.Body.String())
	}
	var assets struct {
		Items []struct {
			ID     uint64 `json:"id"`
			Symbol string `json:"symbol"`
			Alias  string `json:"alias"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.Data, &assets); err != nil || len(assets.Items) != 0 {
		t.Fatalf("empty assets = %+v, %v", assets, err)
	}

	w, resp = e.call(t, http.MethodPost, "/api/ledger/portfolio/assets", uid, "", map[string]any{"symbol": "600519"})
	if w.Code != http.StatusOK {
		t.Fatalf("create asset: %d %s", w.Code, w.Body.String())
	}
	var asset struct {
		ID    uint64 `json:"id"`
		Alias string `json:"alias"`
	}
	if err := json.Unmarshal(resp.Data, &asset); err != nil || asset.ID == 0 {
		t.Fatalf("asset = %+v, %v", asset, err)
	}

	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/assets", uid, "", nil)
	if err := json.Unmarshal(resp.Data, &assets); err != nil || len(assets.Items) != 1 || assets.Items[0].ID != asset.ID {
		t.Fatalf("assets = %+v, %v", assets, err)
	}

	assetPath := "/api/ledger/portfolio/assets/" + strconv.FormatUint(asset.ID, 10)
	w, resp = e.call(t, http.MethodPatch, assetPath, uid, "", map[string]any{"alias": "券商账户"})
	if w.Code != http.StatusOK {
		t.Fatalf("patch asset: %d %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(resp.Data, &asset); err != nil || asset.Alias != "券商账户" {
		t.Fatalf("patched asset = %+v, %v", asset, err)
	}
	if w, _ := e.call(t, http.MethodPatch, "/api/ledger/portfolio/assets/abc", uid, "", map[string]any{"alias": "x"}); w.Code != http.StatusBadRequest {
		t.Fatalf("patch bad id = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodPatch, "/api/ledger/portfolio/assets/999999", uid, "", map[string]any{"alias": "x"}); w.Code != http.StatusNotFound {
		t.Fatalf("patch missing asset = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/assets", uid, "", "not-an-object"); w.Code != http.StatusBadRequest {
		t.Fatalf("create asset bad json = %d", w.Code)
	}

	// 交易：先空列表，录入后再列出并删除。
	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/trades", uid, "", nil)
	var trades struct {
		Items []struct {
			ID     uint64 `json:"id"`
			Symbol string `json:"symbol"`
			Name   string `json:"name"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.Data, &trades); err != nil || len(trades.Items) != 0 {
		t.Fatalf("empty trades = %+v, %v", trades, err)
	}

	w, resp = e.call(t, http.MethodPost, "/api/ledger/portfolio/trades", uid, "", map[string]any{
		"asset_id": asset.ID, "trade_date": "2026-01-05", "direction": "buy",
		"shares_scaled": 1_000_000, "price_scaled": 500_000, "note": "底仓",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create trade: %d %s", w.Code, w.Body.String())
	}
	var trade struct {
		ID uint64 `json:"id"`
	}
	if err := json.Unmarshal(resp.Data, &trade); err != nil || trade.ID == 0 {
		t.Fatalf("trade = %+v, %v", trade, err)
	}
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/trades", uid, "", "not-an-object"); w.Code != http.StatusBadRequest {
		t.Fatalf("create trade bad json = %d", w.Code)
	}

	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/trades", uid, "", nil)
	if err := json.Unmarshal(resp.Data, &trades); err != nil || len(trades.Items) != 1 || trades.Items[0].Name != "贵州茅台" {
		t.Fatalf("trades = %+v, %v", trades, err)
	}

	tradePath := "/api/ledger/portfolio/trades/" + strconv.FormatUint(trade.ID, 10)
	if w, _ := e.call(t, http.MethodDelete, tradePath, uid, "", nil); w.Code != http.StatusOK {
		t.Fatalf("delete trade = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodDelete, tradePath, uid, "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("delete trade twice = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodDelete, "/api/ledger/portfolio/trades/abc", uid, "", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("delete trade bad id = %d", w.Code)
	}

	// 期初现金：默认零值，写入后可读。
	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/cash", uid, "", nil)
	var cash struct {
		Currency     string `json:"currency"`
		OpeningCents int64  `json:"opening_cents"`
	}
	if err := json.Unmarshal(resp.Data, &cash); err != nil || cash.Currency != "CNY" || cash.OpeningCents != 0 {
		t.Fatalf("default cash = %+v, %v", cash, err)
	}
	if w, _ := e.call(t, http.MethodPut, "/api/ledger/portfolio/cash", uid, "", map[string]any{
		"currency": "CNY", "opening_date": "2026-01-02", "opening_cents": 100_000,
	}); w.Code != http.StatusOK {
		t.Fatalf("set cash = %d", w.Code)
	}
	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/cash", uid, "", nil)
	if err := json.Unmarshal(resp.Data, &cash); err != nil || cash.OpeningCents != 100_000 {
		t.Fatalf("cash = %+v, %v", cash, err)
	}
	if w, _ := e.call(t, http.MethodPut, "/api/ledger/portfolio/cash", uid, "", "not-an-object"); w.Code != http.StatusBadRequest {
		t.Fatalf("set cash bad json = %d", w.Code)
	}

	// 外部资金流水：列表 → 新增 → 列表 → 删除。
	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/cash-flows", uid, "", nil)
	var flows struct {
		Items []struct {
			ID uint64 `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.Data, &flows); err != nil || len(flows.Items) != 0 {
		t.Fatalf("empty cash flows = %+v, %v", flows, err)
	}
	w, resp = e.call(t, http.MethodPost, "/api/ledger/portfolio/cash-flows", uid, "", map[string]any{
		"flow_date": "2026-01-03", "direction": "in", "amount_cents": 50_000, "note": "追加",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create cash flow: %d %s", w.Code, w.Body.String())
	}
	var flow struct {
		ID uint64 `json:"id"`
	}
	if err := json.Unmarshal(resp.Data, &flow); err != nil || flow.ID == 0 {
		t.Fatalf("cash flow = %+v, %v", flow, err)
	}
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/cash-flows", uid, "", "not-an-object"); w.Code != http.StatusBadRequest {
		t.Fatalf("create cash flow bad json = %d", w.Code)
	}
	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/cash-flows", uid, "", nil)
	if err := json.Unmarshal(resp.Data, &flows); err != nil || len(flows.Items) != 1 || flows.Items[0].ID != flow.ID {
		t.Fatalf("cash flows = %+v, %v", flows, err)
	}
	flowPath := "/api/ledger/portfolio/cash-flows/" + strconv.FormatUint(flow.ID, 10)
	if w, _ := e.call(t, http.MethodDelete, flowPath, uid, "", nil); w.Code != http.StatusOK {
		t.Fatalf("delete cash flow = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodDelete, flowPath, uid, "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("delete cash flow twice = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodDelete, "/api/ledger/portfolio/cash-flows/abc", uid, "", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("delete cash flow bad id = %d", w.Code)
	}

	// 现金调整：列表 → 新增 → 列表 → 删除。
	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/cash-adjustments", uid, "", nil)
	var adjustments struct {
		Items []struct {
			ID   uint64 `json:"id"`
			Kind string `json:"kind"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.Data, &adjustments); err != nil || len(adjustments.Items) != 0 {
		t.Fatalf("empty adjustments = %+v, %v", adjustments, err)
	}
	w, resp = e.call(t, http.MethodPost, "/api/ledger/portfolio/cash-adjustments", uid, "", map[string]any{
		"symbol": "600519", "kind": "dividend", "adjust_date": "2026-01-06", "amount_cents": 1_000,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create cash adjustment: %d %s", w.Code, w.Body.String())
	}
	var adjustment struct {
		ID   uint64 `json:"id"`
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(resp.Data, &adjustment); err != nil || adjustment.ID == 0 || adjustment.Kind != "dividend" {
		t.Fatalf("cash adjustment = %+v, %v", adjustment, err)
	}
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/cash-adjustments", uid, "", "not-an-object"); w.Code != http.StatusBadRequest {
		t.Fatalf("create adjustment bad json = %d", w.Code)
	}
	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/cash-adjustments", uid, "", nil)
	if err := json.Unmarshal(resp.Data, &adjustments); err != nil || len(adjustments.Items) != 1 {
		t.Fatalf("adjustments = %+v, %v", adjustments, err)
	}
	adjustPath := "/api/ledger/portfolio/cash-adjustments/" + strconv.FormatUint(adjustment.ID, 10)
	if w, _ := e.call(t, http.MethodDelete, adjustPath, uid, "", nil); w.Code != http.StatusOK {
		t.Fatalf("delete adjustment = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodDelete, adjustPath, uid, "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("delete adjustment twice = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodDelete, "/api/ledger/portfolio/cash-adjustments/abc", uid, "", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("delete adjustment bad id = %d", w.Code)
	}

	// 份额调整：列表 → 新增 → 列表 → 删除。
	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/share-adjustments", uid, "", nil)
	var shareAdjustments struct {
		Items []struct {
			ID         uint64 `json:"id"`
			Kind       string `json:"kind"`
			RatioFrom  int64  `json:"ratio_from"`
			RatioTo    int64  `json:"ratio_to"`
			AdjustDate string `json:"adjust_date"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.Data, &shareAdjustments); err != nil || len(shareAdjustments.Items) != 0 {
		t.Fatalf("empty share adjustments = %+v, %v", shareAdjustments, err)
	}
	w, resp = e.call(t, http.MethodPost, "/api/ledger/portfolio/share-adjustments", uid, "", map[string]any{
		"symbol": "600519", "kind": "merge", "adjust_date": "2026-01-07",
		"ratio_from": 2, "ratio_to": 1, "note": "份额合并",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create share adjustment: %d %s", w.Code, w.Body.String())
	}
	var shareAdjustment struct {
		ID        uint64 `json:"id"`
		Kind      string `json:"kind"`
		RatioFrom int64  `json:"ratio_from"`
		RatioTo   int64  `json:"ratio_to"`
	}
	if err := json.Unmarshal(resp.Data, &shareAdjustment); err != nil || shareAdjustment.ID == 0 ||
		shareAdjustment.Kind != "merge" || shareAdjustment.RatioFrom != 2 || shareAdjustment.RatioTo != 1 {
		t.Fatalf("share adjustment = %+v, %v", shareAdjustment, err)
	}
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/share-adjustments", uid, "", "not-an-object"); w.Code != http.StatusBadRequest {
		t.Fatalf("create share adjustment bad json = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/share-adjustments", uid, "", map[string]any{
		"symbol": "600519", "kind": "merge", "adjust_date": "2026-01-07",
		"ratio_from": 1, "ratio_to": 2,
	}); w.Code != http.StatusBadRequest {
		t.Fatalf("create share adjustment bad ratio = %d", w.Code)
	}
	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/share-adjustments", uid, "", nil)
	if err := json.Unmarshal(resp.Data, &shareAdjustments); err != nil || len(shareAdjustments.Items) != 1 ||
		shareAdjustments.Items[0].Kind != "merge" || shareAdjustments.Items[0].AdjustDate != "2026-01-07" {
		t.Fatalf("share adjustments = %+v, %v", shareAdjustments, err)
	}
	shareAdjustPath := "/api/ledger/portfolio/share-adjustments/" + strconv.FormatUint(shareAdjustment.ID, 10)
	if w, _ := e.call(t, http.MethodDelete, shareAdjustPath, uid, "", nil); w.Code != http.StatusOK {
		t.Fatalf("delete share adjustment = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodDelete, shareAdjustPath, uid, "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("delete share adjustment twice = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodDelete, "/api/ledger/portfolio/share-adjustments/abc", uid, "", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("delete share adjustment bad id = %d", w.Code)
	}
}
