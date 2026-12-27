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

func TestRandomEncryptionAndStableLookup(t *testing.T) {
	p := protector(t, strings.Repeat("a", 32))
	const number = " ab-12 34 "
	a, b := p.Encrypt(number), p.Encrypt(number)
	if bytes.Equal(a, b) {
		t.Fatal("repeated ciphertext")
	}
	for _, data := range [][]byte{a, b} {
		if got, err := p.Decrypt(data); err != nil || got != number {
			t.Fatal("original number did not round-trip")
		}
	}
	first := p.Lookup("passport", number)
	if !bytes.Equal(first, p.Lookup("passport", number)) {
		t.Fatal("unstable lookup")
	}
}

func TestLookupNormalizationAndKind(t *testing.T) {
	p := protector(t, strings.Repeat("a", 32))
	got := p.Lookup("passport", "\tab-12 34 \n")
	if !bytes.Equal(got, p.Lookup("passport", "AB-12 34")) {
		t.Fatal("expected trimmed uppercase lookup")
	}
	mac := hmac.New(sha256.New, append([]byte{1}, make([]byte, 31)...))
	mac.Write([]byte("\x00\x00\x00\x00\x00\x00\x00\x08passportAB-12 34"))
	if !bytes.Equal(got, mac.Sum(nil)) {
		t.Fatal("unexpected HMAC input or key")
	}
	for _, pair := range [][2]string{{"resident", "AB-12 34"}, {"passport", "AB1234"}, {"passportA", "B-12 34"}} {
		if bytes.Equal(got, p.Lookup(pair[0], pair[1])) {
			t.Error("distinct inputs matched")
		}
	}
}

func TestDecryptRejectsTamperingAndWrongKey(t *testing.T) {
	key, wrong := strings.Repeat("a", 32), strings.Repeat("b", 32)
	p := protector(t, key)
	const number = "test-number"
	data := p.Encrypt(number)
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
