package handler

import (
	"encoding/json"
	"net/http"
	"testing"

	"peak/libs/domain"
)

func TestDividendReinvestmentEndpoint(t *testing.T) {
	e := setup(t)
	const uid = 32
	e.consent(t, uid)

	w, resp := e.call(t, http.MethodPost, "/api/ledger/portfolio/assets", uid, "", map[string]any{"symbol": "110011"})
	if w.Code != http.StatusOK {
		t.Fatalf("create asset: %d %s", w.Code, w.Body.String())
	}
	if err := e.db.Create(&domain.MarketQuote{
		Symbol: "110011", TradeDate: "2026-01-06", PriceScaled: 12_500, Source: "tencent",
	}).Error; err != nil {
		t.Fatalf("seed quote: %v", err)
	}

	w, resp = e.call(t, http.MethodPost, "/api/ledger/portfolio/dividend-reinvestments", uid, "", map[string]any{
		"symbol": "110011", "adjust_date": "2026-01-06", "shares_scaled": 800_000, "note": "红利再投资",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("reinvest: %d %s", w.Code, w.Body.String())
	}
	var view struct {
		Adjustment struct {
			ID          uint64 `json:"id"`
			Kind        string `json:"kind"`
			AmountCents int64  `json:"amount_cents"`
		} `json:"adjustment"`
		Trade struct {
			ID           uint64 `json:"id"`
			Direction    string `json:"direction"`
			SharesScaled int64  `json:"shares_scaled"`
			AmountCents  int64  `json:"amount_cents"`
		} `json:"trade"`
		PriceScaled int64  `json:"price_scaled"`
		PriceDate   string `json:"price_date"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := json.Unmarshal(resp.Data, &view); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if view.PriceScaled != 12_500 || view.PriceDate != "2026-01-06" || view.AmountCents != 10_000 ||
		view.Adjustment.ID == 0 || view.Adjustment.Kind != domain.LedgerCashDividend || view.Adjustment.AmountCents != 10_000 ||
		view.Trade.ID == 0 || view.Trade.Direction != domain.LedgerTradeBuy || view.Trade.SharesScaled != 800_000 ||
		view.Trade.AmountCents != 10_000 {
		t.Fatalf("view = %+v", view)
	}

	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/trades", uid, "", nil)
	var trades struct {
		Items []struct {
			ID uint64 `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.Data, &trades); err != nil || len(trades.Items) != 1 || trades.Items[0].ID != view.Trade.ID {
		t.Fatalf("trades = %+v, %v", trades, err)
	}
	_, resp = e.call(t, http.MethodGet, "/api/ledger/portfolio/cash-adjustments", uid, "", nil)
	var adjustments struct {
		Items []struct {
			ID uint64 `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.Data, &adjustments); err != nil || len(adjustments.Items) != 1 || adjustments.Items[0].ID != view.Adjustment.ID {
		t.Fatalf("adjustments = %+v, %v", adjustments, err)
	}

	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/dividend-reinvestments", uid, "", "not-an-object"); w.Code != http.StatusBadRequest {
		t.Fatalf("bad json = %d", w.Code)
	}
	if w, _ := e.call(t, http.MethodPost, "/api/ledger/portfolio/dividend-reinvestments", uid, "", map[string]any{
		"symbol": "999999", "adjust_date": "2026-01-06", "shares_scaled": 100_000, "price_scaled": 12_500,
	}); w.Code != http.StatusBadRequest {
		t.Fatalf("unknown symbol = %d", w.Code)
	}
}
