// Package identitynumber protects identity numbers for storage and duplicate detection.
package identitynumber

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"strings"

	"stds/backend/internal/platform/infrastructure/secretbox"
)

type Protector struct {
	box       *secretbox.Box
	lookupKey [32]byte
}

func New(box *secretbox.Box, lookupKey [32]byte) *Protector {
	return &Protector{box: box, lookupKey: lookupKey}
}

func (p *Protector) Encrypt(number string) []byte {
	return p.box.Seal([]byte(number))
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
func (p *Protector) Lookup(kind, number string) []byte {
	mac := hmac.New(sha256.New, p.lookupKey[:])
	mac.Write(binary.BigEndian.AppendUint64(nil, uint64(len(kind))))
	mac.Write([]byte(kind))
	mac.Write([]byte(strings.ToUpper(strings.TrimSpace(number))))
	return mac.Sum(nil)
}
