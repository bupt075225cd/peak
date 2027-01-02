package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

// TestPortfolioEndpoints 覆盖自动化资产核算的主链路：
// 资产库 → 交易（含超卖与未知价确认）→ 期初现金 → 收益聚合 → 校准 → 行情状态。
func TestPortfolioEndpoints(t *testing.T) {
	e := setup(t)
	const uid = 21
	e.consent(t, uid)

	// 代码搜索：测试字典应能命中贵州茅台。
	w, resp := e.call(t, http.MethodGet, "/api/ledger/market-symbols?q=600519", uid, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("search symbols: %d %s", w.Code, w.Body.String())
	}
	var symbols struct {
		Items []struct {
			Symbol string `json:"symbol"`
			Name   string `json:"name"`
			Kind   string `json:"kind"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.Data, &symbols); err != nil || len(symbols.Items) == 0 {
		t.Fatalf("symbols = %+v, %v", symbols, err)
	}
	if symbols.Items[0].Symbol != "600519" || symbols.Items[0].Kind != "stock" {
		t.Fatalf("symbol = %+v", symbols.Items[0])
	}

	// 新增资产：名称由字典带出，重复添加被拒绝。
	w, resp = e.call(t, http.MethodPost, "/api/ledger/portfolio/assets", uid, "", map[string]any{"symbol": "600519"})
	if w.Code != http.StatusOK {
		t.Fatalf("create asset: %d %s", w.Code, w.Body.String())
	}
	var asset struct {
		ID     uint64 `json:"id"`
		Symbol string `json:"symbol"`
		Name   string `json:"name"`
		Kind   string `json:"kind"`
	}
	if err := json.Unmarshal(resp.Data, &asset); err != nil || asset.ID == 0 {
		t.Fatalf("asset = %+v, %v", asset, err)
	}
	if asset.Symbol != "600519" || asset.Name != "贵州茅台" || asset.Kind != "stock" {
		t.Fatalf("asset = %+v", asset)
	}
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/assets", uid, "", map[string]any{"symbol": "600519"}); w.Code != http.StatusBadRequest {
		t.Fatalf("duplicate asset = %d", w.Code)
	}

	// 交易校验：非法方向、数量精度、超卖。
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/trades", uid, "", map[string]any{
		"asset_id": asset.ID, "trade_date": "2026-01-05", "direction": "move",
		"shares_scaled": 1_000_000, "price_scaled": 500_000,
	}); w.Code != http.StatusBadRequest {
		t.Fatalf("bad direction = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/trades", uid, "", map[string]any{
		"asset_id": asset.ID, "trade_date": "2026-01-05", "direction": "buy",
		"shares_scaled": 5_000, "price_scaled": 500_000,
	}); w.Code != http.StatusBadRequest {
		t.Fatalf("fractional stock shares = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/trades", uid, "", map[string]any{
		"asset_id": asset.ID, "trade_date": "2026-01-05", "direction": "sell",
		"shares_scaled": 2_000_000, "price_scaled": 500_000,
	}); w.Code != http.StatusBadRequest {
		t.Fatalf("oversell = %d", w.Code)
	}

	// 买入 100 股 @ 50 元 = 5,000.00 元。
	w, resp = e.call(t, http.MethodPost, "/api/ledger/portfolio/trades", uid, "", map[string]any{
		"asset_id": asset.ID, "trade_date": "2026-01-05", "direction": "buy",
		"shares_scaled": 1_000_000, "price_scaled": 500_000,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("buy: %d %s", w.Code, w.Body.String())
	}
	var buy struct {
		ID          uint64 `json:"id"`
		AmountCents int64  `json:"amount_cents"`
		Status      string `json:"status"`
	}
	if err := json.Unmarshal(resp.Data, &buy); err != nil || buy.AmountCents != 500_000 || buy.Status != "confirmed" {
		t.Fatalf("buy = %+v, %v", buy, err)
	}

	// 卖出 40 股 @ 60 元 = 2,400.00 元。
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/trades", uid, "", map[string]any{
		"asset_id": asset.ID, "trade_date": "2026-01-06", "direction": "sell",
		"shares_scaled": 400_000, "price_scaled": 600_000,
	}); w.Code != http.StatusOK {
		t.Fatalf("sell = %d", w.Code)
	}

	// 入金 10,000 元 + 期初现金 0。
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/cash-flows", uid, "", map[string]any{
		"flow_date": "2026-01-02", "direction": "in", "amount_cents": 1_000_000, "note": "转入",
	}); w.Code != http.StatusOK {
		t.Fatalf("cash flow = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodPut, "/api/ledger/portfolio/cash", uid, "", map[string]any{
		"currency": "CNY", "opening_date": "2026-01-02", "opening_cents": 0,
	}); w.Code != http.StatusOK {
		t.Fatalf("opening cash = %d", w.Code)
	}

	// 收益聚合：现金 = 10,000 - 5,000 + 2,400 = 7,400 元；持仓 60 股。
	w, resp = e.call(t, http.MethodGet, "/api/ledger/returns", uid, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("returns: %d %s", w.Code, w.Body.String())
	}
	var view struct {
		Scope         string   `json:"scope"`
		AssetCents    int64    `json:"asset_cents"`
		CashCents     int64    `json:"cash_cents"`
		Days          int      `json:"days"`
		RecordCount   int      `json:"record_count"`
		FlowCount     int      `json:"flow_count"`
		PendingTrades int      `json:"pending_trades"`
		TWR           *float64 `json:"twr"`
		LastQuoteDate string   `json:"last_quote_date"`
		Series        []struct {
			Date string `json:"date"`
		} `json:"series"`
		Positions []struct {
			Symbol       string `json:"symbol"`
			SharesScaled int64  `json:"shares_scaled"`
			ValueCents   int64  `json:"value_cents"`
		} `json:"positions"`
		AssetSeries []struct {
			Symbol string `json:"symbol"`
			Series []struct {
				Date string `json:"date"`
			} `json:"series"`
		} `json:"asset_series"`
	}
	if err := json.Unmarshal(resp.Data, &view); err != nil {
		t.Fatalf("decode returns: %v", err)
	}
	if view.Scope != "investment" || view.CashCents != 740_000 || view.FlowCount != 1 || view.RecordCount != 2 {
		t.Fatalf("returns view = %+v", view)
	}
	if len(view.Positions) != 1 || view.Positions[0].SharesScaled != 600_000 {
		t.Fatalf("positions = %+v", view.Positions)
	}
	if len(view.AssetSeries) != 1 || view.AssetSeries[0].Symbol != "600519" || len(view.AssetSeries[0].Series) == 0 {
		t.Fatalf("asset series = %+v", view.AssetSeries)
	}
	if len(view.Series) < 2 || view.TWR == nil {
		t.Fatalf("series = %d, twr = %v", len(view.Series), view.TWR)
	}
	if view.LastQuoteDate == "" {
		t.Fatal("expected quotes to be synced")
	}

	// 场外基金未知价申购：先 pending，确认净值后参与持仓。
	w, resp = e.call(t, http.MethodPost, "/api/ledger/portfolio/assets", uid, "", map[string]any{"symbol": "110011"})
	if w.Code != http.StatusOK {
		t.Fatalf("create otc asset: %d %s", w.Code, w.Body.String())
	}
	var otc struct {
		ID   uint64 `json:"id"`
		Kind string `json:"kind"`
	}
	_ = json.Unmarshal(resp.Data, &otc)
	w, resp = e.call(t, http.MethodPost, "/api/ledger/portfolio/trades", uid, "", map[string]any{
		"asset_id": otc.ID, "trade_date": "2026-01-07", "direction": "buy",
		"shares_scaled": 1_000_000, "unknown_price": true,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("unknown price trade: %d %s", w.Code, w.Body.String())
	}
	var pending struct {
		ID     uint64 `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(resp.Data, &pending); err != nil || pending.Status != "pending_nav" {
		t.Fatalf("pending = %+v, %v", pending, err)
	}
	w, resp = e.call(t, http.MethodGet, "/api/ledger/returns", uid, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("returns after pending: %d", w.Code)
	}
	_ = json.Unmarshal(resp.Data, &view)
	if view.PendingTrades != 1 || len(view.Positions) != 1 {
		t.Fatalf("pending view = %+v", view)
	}
	w, resp = e.call(t, http.MethodPost, "/api/ledger/portfolio/trades/"+strconv.FormatUint(pending.ID, 10)+"/confirm", uid, "", map[string]any{
		"price_scaled": 15_000,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("confirm nav: %d %s", w.Code, w.Body.String())
	}
	var confirmed struct {
		Status      string `json:"status"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := json.Unmarshal(resp.Data, &confirmed); err != nil || confirmed.Status != "confirmed" || confirmed.AmountCents != 15_000 {
		t.Fatalf("confirmed = %+v, %v", confirmed, err)
	}

	// 手工校准：写入、列出、跨主体删除、删除、非法 ID。
	w, resp = e.call(t, http.MethodPost, "/api/ledger/portfolio/adjustments", uid, "", map[string]any{
		"value_date": "2026-01-06", "value_cents": 123_456, "reason": "missing_quote",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("adjustment: %d %s", w.Code, w.Body.String())
	}
	var adjustment struct {
		ID     uint64 `json:"id"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(resp.Data, &adjustment); err != nil || adjustment.ID == 0 || adjustment.Reason != "missing_quote" {
		t.Fatalf("adjustment = %+v, %v", adjustment, err)
	}
	if w, _ := e.call(t, http.MethodGet, "/api/ledger/portfolio/adjustments", uid, "", nil); w.Code != http.StatusOK {
		t.Fatalf("list adjustments = %d", w.Code)
	}
	const other = 22
	e.consent(t, other)
	path := "/api/ledger/portfolio/adjustments/" + strconv.FormatUint(adjustment.ID, 10)
	if w, resp := e.call(t, http.MethodDelete, path, other, "", nil); w.Code != http.StatusNotFound || resp.Code != 1004 {
		t.Fatalf("cross-owner delete = %d/%d", w.Code, resp.Code)
	}
	if w, _ := e.call(t, http.MethodDelete, path, uid, "", nil); w.Code != http.StatusOK {
		t.Fatalf("delete adjustment = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodDelete, "/api/ledger/portfolio/adjustments/abc", uid, "", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("bad id = %d", w.Code)
	}

	// 行情状态与手动刷新。
	w, resp = e.call(t, http.MethodGet, "/api/ledger/marketdata/status", uid, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("market status: %d %s", w.Code, w.Body.String())
	}
	var status struct {
		Provider       string  `json:"provider"`
		TrackedSymbols int     `json:"tracked_symbols"`
		Coverage       float64 `json:"coverage_percent"`
	}
	if err := json.Unmarshal(resp.Data, &status); err != nil || status.Provider == "" || status.TrackedSymbols != 2 {
		t.Fatalf("status = %+v, %v", status, err)
	}
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/marketdata/refresh", uid, "", nil); w.Code != http.StatusOK {
		t.Fatalf("refresh quotes = %d", w.Code)
	}
}

// 收益接口 member_id 参数：非法值拒绝，0 表示只看未归属记录。
func TestReturnsMemberFilterParam(t *testing.T) {
	e := setup(t)
	const uid = 31
	e.consent(t, uid)

	if w, _ := e.call(t, http.MethodGet, "/api/ledger/returns?member_id=abc", uid, "", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("bad member_id = %d", w.Code)
	}
	w, resp := e.call(t, http.MethodGet, "/api/ledger/returns?member_id=0", uid, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("unowned returns: %d %s", w.Code, w.Body.String())
	}
	var view struct {
		Positions []struct {
			Symbol string `json:"symbol"`
		} `json:"positions"`
	}
	if err := json.Unmarshal(resp.Data, &view); err != nil {
		t.Fatalf("decode returns: %v", err)
	}
	if len(view.Positions) != 0 {
		t.Fatalf("unowned positions = %+v", view.Positions)
	}
}

func TestTradeRiskTypeAndEditEndpoints(t *testing.T) {
	e := setup(t)
	const uid = 32
	e.consent(t, uid)

	w, resp := e.call(t, http.MethodPost, "/api/ledger/portfolio/assets", uid, "", map[string]any{"symbol": "600519"})
	if w.Code != http.StatusOK {
		t.Fatalf("create asset: %d %s", w.Code, w.Body.String())
	}
	var asset struct {
		ID uint64 `json:"id"`
	}
	if err := json.Unmarshal(resp.Data, &asset); err != nil {
		t.Fatalf("decode asset: %v", err)
	}
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/trades", uid, "", map[string]any{
		"asset_id": asset.ID, "trade_date": "2026-01-05", "direction": "buy",
		"shares_scaled": 1_000_000, "price_scaled": 500_000, "risk_type": "high",
	}); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid risk = %d", w.Code)
	}
	w, resp = e.call(t, http.MethodPost, "/api/ledger/portfolio/trades", uid, "", map[string]any{
		"asset_id": asset.ID, "trade_date": "2026-01-05", "direction": "buy",
		"shares_scaled": 1_000_000, "price_scaled": 500_000, "risk_type": "stable", "note": "首笔",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create trade: %d %s", w.Code, w.Body.String())
	}
	var created struct {
		ID          uint64 `json:"id"`
		Name        string `json:"name"`
		RiskType    string `json:"risk_type"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := json.Unmarshal(resp.Data, &created); err != nil || created.RiskType != "stable" ||
		created.Name != "贵州茅台" || created.AmountCents != 500_000 {
		t.Fatalf("created = %+v, %v", created, err)
	}
	path := "/api/ledger/portfolio/trades/" + strconv.FormatUint(created.ID, 10)
	w, resp = e.call(t, http.MethodPatch, path, uid, "", map[string]any{
		"risk_type": "long", "note": "调仓",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update trade: %d %s", w.Code, w.Body.String())
	}
	var updated struct {
		RiskType    string `json:"risk_type"`
		Note        string `json:"note"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := json.Unmarshal(resp.Data, &updated); err != nil || updated.RiskType != "long" ||
		updated.Note != "调仓" || updated.AmountCents != 500_000 {
		t.Fatalf("updated = %+v, %v", updated, err)
	}
	if w, _ := e.call(t, http.MethodPatch, path, uid, "", map[string]any{"risk_type": "high"}); w.Code != http.StatusBadRequest {
		t.Fatalf("bad patch risk = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodPatch, path, uid, "", map[string]any{}); w.Code != http.StatusBadRequest {
		t.Fatalf("empty patch = %d", w.Code)
	}
	if w, resp := e.call(t, http.MethodPatch, "/api/ledger/portfolio/trades/9999", uid, "", map[string]any{"note": "x"}); w.Code != http.StatusNotFound || resp.Code != 1004 {
		t.Fatalf("missing patch = %d/%d", w.Code, resp.Code)
	}
	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/trades", uid, "", nil)
	var list struct {
		Items []struct {
			ID       uint64 `json:"id"`
			RiskType string `json:"risk_type"`
			Note     string `json:"note"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.Data, &list); err != nil || len(list.Items) != 1 ||
		list.Items[0].ID != created.ID || list.Items[0].RiskType != "long" || list.Items[0].Note != "调仓" {
		t.Fatalf("list = %+v, %v", list, err)
	}
}
