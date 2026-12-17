package secretbox_test

import (
	"bytes"
	"encoding/base64"
	"testing"

	"stds/backend/internal/platform/infrastructure/secretbox"
)

var key = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))

func TestRoundTrip(t *testing.T) {
	box, err := secretbox.FromBase64(key)
	if err != nil {
		t.Fatal(err)
	}
	sealed := box.Seal([]byte("refresh-token"))
	if bytes.Contains(sealed, []byte("refresh-token")) {
		t.Fatal("ciphertext contains the plaintext")
	}
	got, err := box.Open(sealed)
	if err != nil || string(got) != "refresh-token" {
		t.Fatalf("Open() = %q, %v", got, err)
	}
	if bytes.Equal(sealed, box.Seal([]byte("refresh-token"))) {
		t.Error("two seals of the same plaintext are identical; nonce not random")
	}
}

func TestRejectsTamperingAndWrongKey(t *testing.T) {
	box, _ := secretbox.FromBase64(key)
	sealed := box.Seal([]byte("x"))
	sealed[len(sealed)-1] ^= 1
	if _, err := box.Open(sealed); err == nil {
		t.Error("tampered ciphertext opened")
	}
	other, _ := secretbox.FromBase64(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{8}, 32)))
	if _, err := other.Open(box.Seal([]byte("x"))); err == nil {
		t.Error("ciphertext opened with the wrong key")
	}
}

func TestRejectsBadKeys(t *testing.T) {
	for _, k := range []string{"", "not base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := secretbox.FromBase64(k); err == nil {
			t.Errorf("FromBase64(%q) succeeded, want error", k)
		}
	}
}
