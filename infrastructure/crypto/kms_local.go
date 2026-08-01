package crypto

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
)

// LocalKMS keeps the KEK in process memory. DEV/POC ONLY -- anyone who can
// read process memory or env vars gets the KEK, which breaks the threat
// model this package exists for. factory.go refuses to boot with this in
// production.
type LocalKMS struct {
	aead    cipher.AEAD
	version string
}

func NewLocalKMS(kek []byte, version string) (*LocalKMS, error) {
	if len(kek) != KeySize {
		return nil, errors.New("crypto: KEK must be 32 bytes")
	}
	blk, err := aes.NewCipher(kek)
	if err != nil {
		return nil, err
	}
	a, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	return &LocalKMS{aead: a, version: version}, nil
}

func (l *LocalKMS) Wrap(_ context.Context, scope string, dek []byte) ([]byte, string, error) {
	nonce := make([]byte, l.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, "", err
	}
	return l.aead.Seal(nonce, nonce, dek, []byte(scope)), "local/" + l.version, nil
}

func (l *LocalKMS) Unwrap(_ context.Context, scope string, wrapped []byte) ([]byte, error) {
	ns := l.aead.NonceSize()
	if len(wrapped) < ns {
		return nil, ErrBadCiphertext
	}
	return l.aead.Open(nil, wrapped[:ns], wrapped[ns:], []byte(scope))
}
