package security

import (
	"bytes"
	"testing"
	"time"
)

var macTestTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func TestPortfolioRowCanonicalStableAndSensitive(t *testing.T) {
	asset := AssetRow{
		OwnerRef: "owner", RowUID: "row", Symbol: "600519", Kind: "stock", Market: "SH",
		Currency: "CNY", Archived: false, KeyVersion: 1, UpdatedAt: macTestTime,
		AliasCipher: []byte("alias"),
	}
	if !bytes.Equal(asset.Canonical(), asset.Canonical()) {
		t.Fatal("asset canonical should be stable")
	}
	assetArchived := asset
	assetArchived.Archived = true
	if bytes.Equal(asset.Canonical(), assetArchived.Canonical()) {
		t.Fatal("archived must affect asset canonical")
	}
	assetAlias := asset
	assetAlias.AliasCipher = []byte("other")
	if bytes.Equal(asset.Canonical(), assetAlias.Canonical()) {
		t.Fatal("cipher must affect asset canonical")
	}

	trade := TradeRow{
		OwnerRef: "owner", RowUID: "row", AssetID: 7, Symbol: "600519",
		TradeDate: "2026-01-05", Direction: "buy", Status: "confirmed",
		KeyVersion: 1, UpdatedAt: macTestTime,
		SharesCipher: []byte("s"), PriceCipher: []byte("p"), FeeCipher: []byte("f"),
		AmountCipher: []byte("a"), NoteCipher: []byte("n"),
	}
	if !bytes.Equal(trade.Canonical(), trade.Canonical()) {
		t.Fatal("trade canonical should be stable")
	}
	tradeStatus := trade
	tradeStatus.Status = "pending_nav"
	if bytes.Equal(trade.Canonical(), tradeStatus.Canonical()) {
		t.Fatal("status must affect trade canonical")
	}
	tradeNote := trade
	tradeNote.NoteCipher = []byte("note-2")
	if bytes.Equal(trade.Canonical(), tradeNote.Canonical()) {
		t.Fatal("note cipher must affect trade canonical")
	}
	tradeRisk := trade
	tradeRisk.RiskType = "stable"
	if bytes.Equal(trade.Canonical(), tradeRisk.Canonical()) {
		t.Fatal("risk type must affect trade canonical")
	}
	tradeMember := trade
	tradeMember.MemberID = 3
	tradeMember.MemberCipher = []byte("member")
	if bytes.Equal(trade.Canonical(), tradeMember.Canonical()) {
		t.Fatal("member attribution must affect trade canonical")
	}

	// 交易类型上线前（已含成员归属）的旧行仍可用旧算法校验。
	keys, err := LoadKeys(KeyConfig{AllowDev: true})
	if err != nil {
		t.Fatalf("keys: %v", err)
	}
	legacyRiskMAC := keys.RowMAC(trade.legacyCanonicalNoRisk())
	if !keys.VerifyTradeMAC(trade, legacyRiskMAC) {
		t.Fatal("legacy trade mac without risk must verify default long row")
	}
	if keys.VerifyTradeMAC(tradeRisk, legacyRiskMAC) {
		t.Fatal("legacy mac without risk must not verify stable trade")
	}
	if keys.VerifyTradeMAC(tradeMember, legacyRiskMAC) {
		t.Fatal("legacy mac without risk must not verify row with extra member fields")
	}

	// 成员归属上线前（无成员、无类型）的旧行仍可用旧算法校验。
	legacyMAC := keys.RowMAC(trade.legacyCanonicalNoMember())
	if !keys.VerifyTradeMAC(trade, legacyMAC) {
		t.Fatal("legacy trade mac must verify")
	}
	if keys.VerifyTradeMAC(tradeMember, legacyMAC) {
		t.Fatal("legacy mac must not verify a trade with member attribution")
	}
	tampered := trade
	tampered.MemberID = 4
	if keys.VerifyTradeMAC(tampered, legacyMAC) {
		t.Fatal("legacy verification must reject tampered member id")
	}

	cash := CashAccountRow{
		OwnerRef: "owner", RowUID: "row", Currency: "CNY", OpeningDate: "2026-01-01",
		KeyVersion: 1, UpdatedAt: macTestTime, OpeningCipher: []byte("opening"),
	}
	if !bytes.Equal(cash.Canonical(), cash.Canonical()) {
		t.Fatal("cash canonical should be stable")
	}
	cashDate := cash
	cashDate.OpeningDate = "2026-01-02"
	if bytes.Equal(cash.Canonical(), cashDate.Canonical()) {
		t.Fatal("opening date must affect cash canonical")
	}
	cashCipher := cash
	cashCipher.OpeningCipher = []byte("other")
	if bytes.Equal(cash.Canonical(), cashCipher.Canonical()) {
		t.Fatal("opening cipher must affect cash canonical")
	}

	adjust := CashAdjustRow{
		OwnerRef: "owner", RowUID: "row", Symbol: "600519", Kind: "dividend",
		AdjustDate: "2026-01-06", KeyVersion: 1, UpdatedAt: macTestTime,
		AmountCipher: []byte("amount"), NoteCipher: []byte("note"),
	}
	if !bytes.Equal(adjust.Canonical(), adjust.Canonical()) {
		t.Fatal("adjust canonical should be stable")
	}
	adjustKind := adjust
	adjustKind.Kind = "fee"
	if bytes.Equal(adjust.Canonical(), adjustKind.Canonical()) {
		t.Fatal("kind must affect adjust canonical")
	}
	adjustAmount := adjust
	adjustAmount.AmountCipher = []byte("amount-2")
	if bytes.Equal(adjust.Canonical(), adjustAmount.Canonical()) {
		t.Fatal("amount cipher must affect adjust canonical")
	}
	adjustMember := adjust
	adjustMember.MemberID = 2
	adjustMember.MemberCipher = []byte("member")
	if bytes.Equal(adjust.Canonical(), adjustMember.Canonical()) {
		t.Fatal("member attribution must affect adjust canonical")
	}
	legacyAdjustMAC := keys.RowMAC(adjust.legacyCanonical())
	if !keys.VerifyCashAdjustMAC(adjust, legacyAdjustMAC) {
		t.Fatal("legacy adjust mac must verify")
	}
	if keys.VerifyCashAdjustMAC(adjustMember, legacyAdjustMAC) {
		t.Fatal("legacy adjust mac must not verify a row with member attribution")
	}
}

func TestCashflowEntryRowMAC(t *testing.T) {
	keys, err := LoadKeys(KeyConfig{AllowDev: true})
	if err != nil {
		t.Fatalf("keys: %v", err)
	}
	row := CashflowEntryRow{
		OwnerRef: "owner", RowUID: "row", ItemID: 7, Direction: "income", Month: "2026-03",
		KeyVersion: 1, Version: 1, UpdatedAt: macTestTime,
		AmountCipher: []byte("amount"), NoteCipher: []byte("note"),
	}
	if !bytes.Equal(row.Canonical(), row.Canonical()) {
		t.Fatal("cashflow entry canonical should be stable")
	}
	mac := keys.RowMAC(row.Canonical())
	if !keys.VerifyCashflowEntryMAC(row, mac) {
		t.Fatal("cashflow entry mac must verify")
	}

	item := row
	item.ItemID = 8
	if bytes.Equal(row.Canonical(), item.Canonical()) {
		t.Fatal("item id must affect cashflow entry canonical")
	}
	if keys.VerifyCashflowEntryMAC(item, mac) {
		t.Fatal("mac must not verify a cashflow entry with another item id")
	}

	month := row
	month.Month = "2026-04"
	if bytes.Equal(row.Canonical(), month.Canonical()) {
		t.Fatal("month must affect cashflow entry canonical")
	}

	amount := row
	amount.AmountCipher = []byte("amount-2")
	if bytes.Equal(row.Canonical(), amount.Canonical()) {
		t.Fatal("amount cipher must affect cashflow entry canonical")
	}

	direction := row
	direction.Direction = "expense"
	if bytes.Equal(row.Canonical(), direction.Canonical()) {
		t.Fatal("direction must affect cashflow entry canonical")
	}
}

func TestCashFlowRowMemberMAC(t *testing.T) {
	keys, err := LoadKeys(KeyConfig{AllowDev: true})
	if err != nil {
		t.Fatalf("keys: %v", err)
	}
	row := CashFlowRow{
		OwnerRef: "owner", RowUID: "row", FlowDate: "2026-01-02", Direction: "in",
		KeyVersion: 1, UpdatedAt: macTestTime, AmountCipher: []byte("a"), NoteCipher: []byte("n"),
	}
	legacyMAC := keys.RowMAC(row.legacyCanonical())
	if !keys.VerifyCashFlowMAC(row, legacyMAC) {
		t.Fatal("legacy cash flow mac must verify")
	}
	withMember := row
	withMember.MemberID = 5
	withMember.MemberCipher = []byte("member")
	if keys.VerifyCashFlowMAC(withMember, legacyMAC) {
		t.Fatal("legacy cash flow mac must not verify a row with member attribution")
	}
	if bytes.Equal(row.Canonical(), withMember.Canonical()) {
		t.Fatal("member attribution must affect cash flow canonical")
	}
}

func TestCashflowItemRowYearMAC(t *testing.T) {
	keys, err := LoadKeys(KeyConfig{AllowDev: true})
	if err != nil {
		t.Fatalf("keys: %v", err)
	}
	row := CashflowItemRow{
		OwnerRef: "owner", RowUID: "row", Year: "2026",
		Direction: "income", Kind: "salary", Frequency: "monthly",
		KeyVersion: 1, Version: 1, UpdatedAt: macTestTime,
		NameCipher: []byte("name"), AmountCipher: []byte("amount"),
	}
	mac := keys.RowMAC(row.Canonical())
	if !keys.VerifyCashflowItemMAC(row, mac) {
		t.Fatal("year-scoped cashflow item mac must verify")
	}
	other := row
	other.Year = "2027"
	if bytes.Equal(row.Canonical(), other.Canonical()) {
		t.Fatal("year must affect cashflow item canonical")
	}
	if keys.VerifyCashflowItemMAC(other, mac) {
		t.Fatal("mac must not verify a cashflow item from another year")
	}

	// 年维度上线前的旧行（Year 为空）仍可用不含年度的旧算法校验。
	legacy := row
	legacy.Year = ""
	legacyMAC := keys.RowMAC(legacy.legacyCanonical())
	if !keys.VerifyCashflowItemMAC(legacy, legacyMAC) {
		t.Fatal("legacy cashflow item mac must verify")
	}
	if keys.VerifyCashflowItemMAC(other, legacyMAC) {
		t.Fatal("legacy mac must not verify a row with a year")
	}
}
