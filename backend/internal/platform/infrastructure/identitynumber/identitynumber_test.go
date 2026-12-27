package identitynumber

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"

	"stds/backend/internal/platform/infrastructure/secretbox"
)

func protector(t *testing.T, key string) *Protector {
	t.Helper()
	box, err := secretbox.FromBase64(base64.StdEncoding.EncodeToString([]byte(key)))
	if err != nil {
		t.Fatal(err)
	}
	return New(box, [32]byte{1})
}

func mustEncrypt(t *testing.T, p *Protector, number string) []byte {
	t.Helper()
	data, err := p.Encrypt(number)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func mustLookup(t *testing.T, p *Protector, kind Kind, number string) []byte {
	t.Helper()
	data, err := p.Lookup(kind, number)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestRandomEncryptionAndStableLookup(t *testing.T) {
	p := protector(t, strings.Repeat("a", 32))
	const number = " ａｂ-12　34 "
	a, b := mustEncrypt(t, p, number), mustEncrypt(t, p, number)
	if bytes.Equal(a, b) {
		t.Fatal("repeated ciphertext")
	}
	for _, data := range [][]byte{a, b} {
		if got, err := p.Decrypt(data); err != nil || got != number {
			t.Fatal("original number did not round-trip")
		}
	}
	first := mustLookup(t, p, Passport, number)
	if !bytes.Equal(first, mustLookup(t, p, Passport, number)) {
		t.Fatal("unstable lookup")
	}
}

func TestStoredKindCodes(t *testing.T) {
	if NationalID != "national_id" || ResidentPermit != "resident_permit" || Passport != "passport" || BusinessID != "business_id" {
		t.Fatal("changing a kind code requires recomputing stored lookup values")
	}
}

func TestLookupNormalizationAndKind(t *testing.T) {
	p := protector(t, strings.Repeat("a", 32))
	got := mustLookup(t, p, Passport, "\tab-12 34 \n")
	if !bytes.Equal(got, mustLookup(t, p, Passport, "AB-12 34")) {
		t.Fatal("expected trimmed uppercase lookup")
	}
	mac := hmac.New(sha256.New, append([]byte{1}, make([]byte, 31)...))
	mac.Write([]byte("\x00\x00\x00\x00\x00\x00\x00\x08passportAB-12 34"))
	if !bytes.Equal(got, mac.Sum(nil)) {
		t.Fatal("unexpected HMAC input or key")
	}
	for _, kind := range []Kind{NationalID, ResidentPermit, BusinessID} {
		if bytes.Equal(got, mustLookup(t, p, kind, "AB-12 34")) {
			t.Error("distinct kinds matched")
		}
	}
	for _, number := range []string{"AB1234", "AB-1234", "AB12 34"} {
		if bytes.Equal(got, mustLookup(t, p, Passport, number)) {
			t.Error("distinct inputs matched")
		}
	}
}

func TestLookupFullWidth(t *testing.T) {
	p := protector(t, strings.Repeat("a", 32))
	want := mustLookup(t, p, NationalID, "A123456789")
	for _, value := range []string{"Ａ１２３４５６７８９", " a123456789 ", "　ａ１２３４５６７８９　"} {
		if !bytes.Equal(want, mustLookup(t, p, NationalID, value)) {
			t.Error("equivalent numbers differed")
		}
	}
	if !bytes.Equal(mustLookup(t, p, Passport, "！Ａ　～"), mustLookup(t, p, Passport, "!A ~")) {
		t.Error("full-width punctuation or internal space not folded")
	}
}

func TestLookupRejectsUnknownKind(t *testing.T) {
	p := protector(t, strings.Repeat("a", 32))
	for _, kind := range []Kind{"", "resident", "passportA", "PASSPORT"} {
		got, err := p.Lookup(kind, "B-12 34")
		if err == nil || err.Error() != "unknown identity kind" || got != nil {
			t.Error("expected only a generic kind error")
		}
	}
}

func TestRejectEmptyNumber(t *testing.T) {
	p := protector(t, strings.Repeat("a", 32))
	for _, number := range []string{"", " \t\n", "　"} {
		if got, err := p.Encrypt(number); err == nil || err.Error() != "empty identity number" || got != nil {
			t.Error("expected only a generic encryption input error")
		}
		if got, err := p.Lookup(Passport, number); err == nil || err.Error() != "empty identity number" || got != nil {
			t.Error("expected only a generic lookup input error")
		}
	}
}

func TestDecryptRejectsTamperingAndWrongKey(t *testing.T) {
	key, wrong := strings.Repeat("a", 32), strings.Repeat("b", 32)
	p := protector(t, key)
	const number = "test-number"
	data := mustEncrypt(t, p, number)
	tampered := bytes.Clone(data)
	tampered[len(tampered)-1] ^= 1
	for _, tc := range []struct {
		name string
		p    *Protector
		data []byte
	}{
		{"tampered", p, tampered}, {"wrong key", protector(t, wrong), data}, {"truncated", p, data[:1]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.p.Decrypt(tc.data)
			if err == nil || got != "" {
				t.Fatal("expected decryption failure with no plaintext")
			}
			for _, secret := range []string{number, key, wrong, string(data)} {
				if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), base64.StdEncoding.EncodeToString([]byte(secret))) {
					t.Fatal("sensitive error")
				}
			}
		})
	}
}
