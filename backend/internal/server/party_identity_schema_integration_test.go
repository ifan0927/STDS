//go:build integration

package server_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"stds/backend/internal/platform/infrastructure/identitynumber"
	"stds/backend/internal/platform/infrastructure/secretbox"
)

func testIdentityProtector(t *testing.T) *identitynumber.Protector {
	t.Helper()
	box, err := secretbox.FromBase64(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	return identitynumber.New(box, [32]byte{4})
}

func TestLEASE_026_IdentityStorageSchema(t *testing.T) {
	ctx, pool := t.Context(), openDB(t)
	// Account for every column, even a plaintext copy under an unrelated name.
	var columns []string
	err := pool.QueryRow(ctx, `SELECT array_agg(attname::text ORDER BY attname)
		FROM pg_attribute WHERE attrelid='leasing_party'::regclass AND attnum>0 AND NOT attisdropped`).Scan(&columns)
	want := []string{
		"birth_date", "category", "emergency_contact", "id", "identity_ciphertext", "identity_lookup",
		"identity_type", "legacy_id", "name", "occupation", "registered_address", "source_system",
	}
	if err != nil || !slices.Equal(columns, want) {
		t.Errorf("party columns = %v, %v, want %v", columns, err, want)
	}
	var unique bool
	err = pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT FROM pg_index i JOIN pg_attribute a ON a.attrelid=i.indrelid AND a.attnum=i.indkey[0]
		WHERE i.indrelid='leasing_party'::regclass AND a.attname='identity_lookup'
		AND i.indisunique AND i.indisvalid AND i.indnkeyatts=1)`).Scan(&unique)
	if err != nil || !unique {
		t.Errorf("missing unique identity lookup index: %v", err)
	}
}

func TestLEASE_026_IdentityStorageConstraints(t *testing.T) {
	ctx, pool := t.Context(), openDB(t)
	const insert = `INSERT INTO leasing_party(category,name,identity_type,identity_ciphertext,identity_lookup)
		VALUES ($1,'測試',$2,$3,$4)`
	p := testIdentityProtector(t)
	ciphertext, err := p.Encrypt("TEST1234")
	if err != nil {
		t.Fatal(err)
	}
	lookup, err := p.Lookup("passport", "TEST1234")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, category     string
		kind               any
		ciphertext, lookup []byte
	}{
		{"type only", "person", "passport", nil, nil},
		{"ciphertext only", "person", nil, ciphertext, nil},
		{"lookup only", "person", nil, nil, lookup},
		{"missing type", "person", nil, ciphertext, lookup},
		{"missing ciphertext", "person", "passport", nil, lookup},
		{"missing lookup", "person", "passport", ciphertext, nil},
		{"unknown personal type", "person", "other", ciphertext, lookup},
		{"unknown company type", "company", "other", ciphertext, lookup},
		{"personal business ID", "person", "business_id", ciphertext, lookup},
		{"company national ID", "company", "national_id", ciphertext, lookup},
		{"company permit", "company", "resident_permit", ciphertext, lookup},
		{"company passport", "company", "passport", ciphertext, lookup},
		{"duplicate", "person", "passport", ciphertext, lookup},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			want := "23514"
			if tc.name == "duplicate" {
				for range 2 {
					if _, err = tx.Exec(ctx, insert, "person", nil, nil, nil); err != nil {
						t.Fatal(err)
					}
				}
				if _, err = tx.Exec(ctx, insert, "person", "passport", ciphertext, lookup); err != nil {
					t.Fatal(err)
				}
				want = "23505"
			}
			_, err = tx.Exec(ctx, insert, tc.category, tc.kind, tc.ciphertext, tc.lookup)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != want {
				t.Errorf("got %v, want SQLSTATE %s", err, want)
			}
		})
	}
}
