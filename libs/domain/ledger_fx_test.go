package domain

import "testing"

func TestLedgerFxQuotes(t *testing.T) {
	quotes := LedgerFxQuotes()
	if len(quotes) != 4 {
		t.Fatalf("fx quotes = %+v", quotes)
	}
	for _, q := range quotes {
		if q == LedgerCurrencyCNY || !LedgerFxQuoteValid(q) {
			t.Fatalf("invalid fx quote %q", q)
		}
	}
	if LedgerFxQuoteValid(LedgerCurrencyCNY) || LedgerFxQuoteValid("XYZ") {
		t.Fatal("CNY/unknown must not be fx quotes")
	}
}
