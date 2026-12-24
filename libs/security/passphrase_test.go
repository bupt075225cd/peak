package security

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func testExportPass() string { return "export-pass-123" }

func TestSealExportEnvelopeRoundTrip(t *testing.T) {
	plain := []byte(`{"items":[{"name":"招商银行活期","amount_cents":2200000}]}`)
	sealed, err := SealExportEnvelope(testExportPass(), plain)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if !IsEncryptedExport(sealed) {
		t.Fatal("envelope must be detected as encrypted export")
	}
	if bytes.Contains(sealed, []byte("招商银行")) || bytes.Contains(sealed, []byte("2200000")) {
		t.Fatal("envelope must not contain plaintext")
	}
	got, err := OpenExportEnvelope(testExportPass(), sealed)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("round trip mismatch: %s", got)
	}
}

func TestOpenExportEnvelopeWrongPassphrase(t *testing.T) {
	plain := []byte("secret")
	sealed, err := SealExportEnvelope(testExportPass(), plain)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := OpenExportEnvelope("wrong-pass-999", sealed); err != ErrDecrypt {
		t.Fatalf("wrong passphrase err = %v, want ErrDecrypt", err)
	}
	// 篡改密文同样拒绝。
	var env exportEnvelope
	if err := json.Unmarshal(sealed, &env); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	raw, _ := base64.StdEncoding.DecodeString(env.Ciphertext)
	raw[len(raw)-1] ^= 0x01
	env.Ciphertext = base64.StdEncoding.EncodeToString(raw)
	tampered, _ := json.Marshal(env)
	if _, err := OpenExportEnvelope(testExportPass(), tampered); err != ErrDecrypt {
		t.Fatalf("tampered ciphertext err = %v, want ErrDecrypt", err)
	}
}

func TestValidateExportPassphrase(t *testing.T) {
	for _, pass := range []string{"", "short", strings.Repeat("长", 129)} {
		if err := ValidateExportPassphrase(pass); err != ErrPassphraseInvalid {
			t.Fatalf("passphrase %q err = %v, want ErrPassphraseInvalid", pass, err)
		}
	}
	// 中文按字节计长：4 个汉字 12 字节，合法。
	if err := ValidateExportPassphrase("好好保密密码"); err != nil {
		t.Fatalf("chinese passphrase err = %v", err)
	}
}

func TestOpenExportEnvelopeInvalidOrUnsupported(t *testing.T) {
	sealed, err := SealExportEnvelope(testExportPass(), []byte("data"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}

	cases := map[string]func(env *exportEnvelope){
		"bad format":   func(env *exportEnvelope) { env.Format = "other" },
		"bad version":  func(env *exportEnvelope) { env.Version = 99 },
		"bad kdf":      func(env *exportEnvelope) { env.KDF = "pbkdf2" },
		"missing salt": func(env *exportEnvelope) { env.Salt = "" },
		"short salt":   func(env *exportEnvelope) { env.Salt = base64.StdEncoding.EncodeToString([]byte("1234")) },
		"bad ciphertext": func(env *exportEnvelope) {
			env.Ciphertext = base64.StdEncoding.EncodeToString([]byte("tiny"))
		},
		"huge memory": func(env *exportEnvelope) { env.MemoryKiB = 16 * 1024 * 1024 },
		"huge time":   func(env *exportEnvelope) { env.Time = 1000 },
		"no threads":  func(env *exportEnvelope) { env.Threads = 0 },
	}
	for name, mutate := range cases {
		var env exportEnvelope
		if err := json.Unmarshal(sealed, &env); err != nil {
			t.Fatalf("%s: unmarshal: %v", name, err)
		}
		mutate(&env)
		raw, _ := json.Marshal(env)
		if _, err := OpenExportEnvelope(testExportPass(), raw); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
	if _, err := OpenExportEnvelope(testExportPass(), []byte("not-json")); err != ErrEnvelopeInvalid {
		t.Fatalf("non-json envelope err = %v, want ErrEnvelopeInvalid", err)
	}
}

func TestIsEncryptedExport(t *testing.T) {
	plainExport := []byte(`{"exported_at":"2026-12-23T00:00:00Z","items":[]}`)
	if IsEncryptedExport(plainExport) {
		t.Fatal("plaintext export must not be detected as envelope")
	}
	if IsEncryptedExport([]byte(`{"format":"other-format"}`)) {
		t.Fatal("other format must not be detected")
	}
	if IsEncryptedExport([]byte("not json at all")) {
		t.Fatal("non-json must not be detected")
	}
	sealed, err := SealExportEnvelope(testExportPass(), plainExport)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if !IsEncryptedExport(sealed) {
		t.Fatal("envelope must be detected")
	}
	if !IsEncryptedExport(append([]byte("\n  "), sealed...)) {
		t.Fatal("envelope with leading whitespace must be detected")
	}
}

func TestEnvelopeUniqueness(t *testing.T) {
	plain := []byte("same plaintext")
	first, err := SealExportEnvelope(testExportPass(), plain)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	second, err := SealExportEnvelope(testExportPass(), plain)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if bytes.Equal(first, second) {
		t.Fatal("envelopes must use fresh salt and nonce")
	}
}
