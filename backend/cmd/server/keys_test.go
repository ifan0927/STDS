package main

import (
	"bytes"
	"encoding/base64"
	"log/slog"
	"testing"
)

func TestServerRejectsInvalidKeys(t *testing.T) {
	const token = "TOKEN_ENCRYPTION_KEY"
	const encryption = "IDENTITY_ENCRYPTION_KEY"
	const lookup = "IDENTITY_LOOKUP_KEY"
	key := func(b byte, n int) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, n)) }
	t.Setenv(token, key(1, 32))
	t.Setenv(encryption, key(2, 32))
	t.Setenv(lookup, key(3, 32))
	t.Setenv("APP_BASE_URL", "http://localhost")
	t.Setenv("DATABASE_URL", "invalid")
	t.Setenv("GOOGLE_ALLOWED_DOMAINS", "example.test")
	t.Setenv("GOOGLE_CLIENT_ID", "test")
	t.Setenv("GOOGLE_CLIENT_SECRET", "test")
	if _, _, err := loadProtectors(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{encryption, lookup} {
		for scenario, value := range map[string]string{
			"missing": "", "malformed": "!invalid!", "short": key(4, 31), "long": key(4, 33),
			"token reuse": key(1, 32), "equivalent token": "\n" + key(1, 32),
		} {
			t.Run(name+"/"+scenario, func(t *testing.T) {
				t.Setenv(name, value)
				if err := run(slog.Default()); err == nil || err.Error() != name {
					t.Errorf("expected only %s", name)
				}
			})
		}
	}
	for scenario, value := range map[string]string{"missing": "", "malformed": "!invalid!"} {
		t.Run(token+"/"+scenario, func(t *testing.T) {
			t.Setenv(token, value)
			if err := run(slog.Default()); err == nil || err.Error() != token {
				t.Errorf("expected only %s", token)
			}
		})
	}
	t.Run("equivalent identity keys", func(t *testing.T) {
		t.Setenv(lookup, "\n"+key(2, 32))
		if err := run(slog.Default()); err == nil || err.Error() != lookup {
			t.Errorf("expected only %s", lookup)
		}
	})
	t.Run("shared identity key", func(t *testing.T) {
		t.Setenv(lookup, key(2, 32))
		if err := run(slog.Default()); err == nil || err.Error() != lookup {
			t.Errorf("expected only %s", lookup)
		}
	})
}
