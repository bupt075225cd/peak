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
}
