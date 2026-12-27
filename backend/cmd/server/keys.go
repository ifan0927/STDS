package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"

	"stds/backend/internal/platform/infrastructure/identitynumber"
	"stds/backend/internal/platform/infrastructure/secretbox"
)

func loadProtectors() (*secretbox.Box, *identitynumber.Protector, error) {
	const token = "TOKEN_ENCRYPTION_KEY"
	const encryption = "IDENTITY_ENCRYPTION_KEY"
	const lookup = "IDENTITY_LOOKUP_KEY"

	tokenText, identityText := os.Getenv(token), os.Getenv(encryption)
	tokenBox, err := secretbox.FromBase64(tokenText)
	if err != nil {
		return nil, nil, errors.New(token)
	}
	identityBox, err := secretbox.FromBase64(identityText)
	if err != nil {
		return nil, nil, errors.New(encryption)
	}

	// Compare decoded bytes even when equivalent base64 strings differ.
	tokenKey, _ := base64.StdEncoding.DecodeString(tokenText)
	identityKey, _ := base64.StdEncoding.DecodeString(identityText)
	if bytes.Equal(identityKey, tokenKey) {
		return nil, nil, errors.New(encryption)
	}
	lookupKey, err := base64.StdEncoding.DecodeString(os.Getenv(lookup))
	if err != nil || len(lookupKey) != 32 || bytes.Equal(lookupKey, tokenKey) || bytes.Equal(lookupKey, identityKey) {
		return nil, nil, errors.New(lookup)
	}
	return tokenBox, identitynumber.New(identityBox, [32]byte(lookupKey)), nil
}
