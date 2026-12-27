// Package identitynumber protects identity numbers for storage and duplicate detection.
package identitynumber

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"strings"

	"stds/backend/internal/platform/infrastructure/secretbox"
)

// Kind codes are part of stored lookup values.
type Kind string

const (
	NationalID     Kind = "national_id"
	ResidentPermit Kind = "resident_permit"
	Passport       Kind = "passport"
	BusinessID     Kind = "business_id"
)

type Protector struct {
	box       *secretbox.Box
	lookupKey [32]byte
}

func New(box *secretbox.Box, lookupKey [32]byte) *Protector {
	return &Protector{box: box, lookupKey: lookupKey}
}

func normalize(number string) (string, error) {
	folded := strings.Map(func(r rune) rune {
		switch {
		case r >= 0xFF01 && r <= 0xFF5E:
			return r - 0xFEE0
		case r == 0x3000:
			return ' '
		}
		return r
	}, number)
	normalized := strings.ToUpper(strings.TrimSpace(folded))
	if normalized == "" {
		return "", errors.New("empty identity number")
	}
	return normalized, nil
}

func (p *Protector) Encrypt(number string) ([]byte, error) {
	if _, err := normalize(number); err != nil {
		return nil, err
	}
	return p.box.Seal([]byte(number)), nil
}

func (p *Protector) Decrypt(ciphertext []byte) (string, error) {
	raw, err := p.box.Open(ciphertext)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// Lookup uses the caller's stable kind code. Prefix its byte length so that
// different kind/number pairs cannot produce the same concatenation.
func (p *Protector) Lookup(kind Kind, number string) ([]byte, error) {
	switch kind {
	case NationalID, ResidentPermit, Passport, BusinessID:
	default:
		return nil, errors.New("unknown identity kind")
	}
	normalized, err := normalize(number)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, p.lookupKey[:])
	mac.Write(binary.BigEndian.AppendUint64(nil, uint64(len(kind))))
	mac.Write([]byte(kind))
	mac.Write([]byte(normalized))
	return mac.Sum(nil), nil
}
