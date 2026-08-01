package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"sync"

	"golang.org/x/crypto/hkdf"
)

// Ciphertext layout: [fmt:1][alg:1][keyID:8][nonce:12][ciphertext+tag]
const (
	fmtV1     = 0x01
	algAESGCM = 0x01
	hdrLen    = 1 + 1 + 8 + 12

	// KeySize is the AES-256 key length in bytes -- DEKs, subkeys, and KEKs
	// must all be this size.
	KeySize = 32
)

var ErrBadCiphertext = errors.New("crypto: malformed ciphertext")

// DEK is a decrypted key held in memory. Per-purpose subkeys are cached so
// HKDF isn't recomputed per column per row.
type DEK struct {
	ID      int64
	Version int

	raw     []byte
	mu      sync.RWMutex
	subkeys map[string][]byte
}

func (d *DEK) Zeroize() {
	d.mu.Lock()
	defer d.mu.Unlock()
	wipe(d.raw)
	for k, v := range d.subkeys {
		wipe(v)
		delete(d.subkeys, k)
	}
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// subkey derives a per-column key via HKDF. purpose must bind the full
// context (e.g. "customers.email.enc") -- reusing a purpose across columns
// correlates their ciphertext.
func (d *DEK) subkey(purpose string) ([]byte, error) {
	d.mu.RLock()
	if subkeyBytes, ok := d.subkeys[purpose]; ok {
		d.mu.RUnlock()
		return subkeyBytes, nil
	}
	d.mu.RUnlock()

	subkeyBytes := make([]byte, KeySize)
	hkdfReader := hkdf.New(sha256.New, d.raw, nil, []byte(purpose))
	if _, err := io.ReadFull(hkdfReader, subkeyBytes); err != nil {
		return nil, err
	}

	d.mu.Lock()
	d.subkeys[purpose] = subkeyBytes
	d.mu.Unlock()
	return subkeyBytes, nil
}

func (d *DEK) aead(purpose string) (cipher.AEAD, error) {
	k, err := d.subkey(purpose)
	if err != nil {
		return nil, err
	}
	blk, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(blk)
}

// Encrypt binds aad to the row (e.g. "customers|email|<id>") so a copied
// ciphertext from another row fails GCM tag verification on decrypt.
func Encrypt(d *DEK, purpose string, aad, plaintext []byte) ([]byte, error) {
	if d == nil {
		return nil, errors.New("crypto: nil DEK")
	}
	aead, err := d.aead(purpose)
	if err != nil {
		return nil, err
	}

	out := make([]byte, hdrLen, hdrLen+len(plaintext)+aead.Overhead())
	out[0] = fmtV1
	out[1] = algAESGCM
	binary.BigEndian.PutUint64(out[2:10], uint64(d.ID))
	nonce := out[10:hdrLen]
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}

	fullAAD := append(append([]byte{}, out[:10]...), aad...)
	return aead.Seal(out, nonce, plaintext, fullAAD), nil
}

func Decrypt(d *DEK, purpose string, aad, ct []byte) ([]byte, error) {
	if len(ct) < hdrLen {
		return nil, ErrBadCiphertext
	}
	if ct[0] != fmtV1 || ct[1] != algAESGCM {
		return nil, ErrBadCiphertext
	}
	aead, err := d.aead(purpose)
	if err != nil {
		return nil, err
	}
	fullAAD := append(append([]byte{}, ct[:10]...), aad...)
	return aead.Open(nil, ct[10:hdrLen], ct[hdrLen:], fullAAD)
}

// KeyIDOf reads key_id straight from the ciphertext header, used to batch
// which keys need unwrapping before decrypting a page of rows.
func KeyIDOf(ct []byte) (int64, bool) {
	if len(ct) < hdrLen {
		return 0, false
	}
	return int64(binary.BigEndian.Uint64(ct[2:10])), true
}
