package security

import (
	"testing"
	"time"
)

func TestInsurancePolicyMAC(t *testing.T) {
	keys, err := LoadKeys(KeyConfig{AllowDev: true})
	if err != nil {
		t.Fatalf("load keys: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	row := InsurancePolicyRow{
		OwnerRef: "owner", RowUID: "uid", Category: "medical", Frequency: "yearly",
		MemberID: 7, KeyVersion: 1, Version: 1, UpdatedAt: now,
		NameCipher: []byte("n"), CompanyCipher: []byte("c"),
		InsuredCipher: []byte("i"), PremiumCipher: []byte("p"),
		CoverageCipher: []byte("v"),
	}
	mac := keys.RowMAC(row.Canonical())
	if !keys.VerifyInsurancePolicyMAC(row, mac) {
		t.Fatal("valid mac rejected")
	}
	row.CoverageCipher = []byte("v2")
	if keys.VerifyInsurancePolicyMAC(row, mac) {
		t.Fatal("tampered coverage accepted")
	}
	row.CoverageCipher = []byte("v")
	// 任一字段或密文改动都应导致校验失败。
	row.Category = "life"
	if keys.VerifyInsurancePolicyMAC(row, mac) {
		t.Fatal("tampered category accepted")
	}
	row.Category = "medical"
	row.PremiumCipher = []byte("p2")
	if keys.VerifyInsurancePolicyMAC(row, mac) {
		t.Fatal("tampered cipher accepted")
	}
	if keys.VerifyInsurancePolicyMAC(row, nil) {
		t.Fatal("empty mac accepted")
	}
}
