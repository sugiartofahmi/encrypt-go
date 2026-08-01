package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"regexp"
	"strings"
)

// BlindIndexer deliberately does not use the DEK -- the blind-index key
// needs its own, much longer rotation cycle (rotation requires a
// dual-column backfill), so tying it to the data key would force a bidx
// rotation every time the DEK rotates.
type BlindIndexer struct {
	keys     map[int][]byte // version -> key (32 bytes)
	active   int
	truncate int // 0 = full 32 bytes (required for UNIQUE columns)
}

func NewBlindIndexer(keys map[int][]byte, active, truncate int) (*BlindIndexer, error) {
	if _, ok := keys[active]; !ok {
		return nil, errors.New("crypto: active bidx key missing")
	}
	if truncate < 0 || truncate > sha256.Size {
		return nil, errors.New("crypto: bad truncate length")
	}
	return &BlindIndexer{keys: keys, active: active, truncate: truncate}, nil
}

func (b *BlindIndexer) ActiveVersion() int { return b.active }

// Compute includes column in the MAC so a blind index on one column (e.g.
// email) doesn't correlate with another (e.g. phone) even if the
// underlying values happen to match.
func (b *BlindIndexer) Compute(version int, column, normalized string) ([]byte, error) {
	key, ok := b.keys[version]
	if !ok {
		return nil, errors.New("crypto: unknown bidx key version")
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(column))
	mac.Write([]byte{0x00})
	mac.Write([]byte(normalized))
	sum := mac.Sum(nil)
	if b.truncate > 0 {
		return sum[:b.truncate], nil
	}
	return sum, nil
}

// ComputeUnique always uses the full MAC. Truncation is fine for
// k-anonymity on searchable columns, but collides directly with UNIQUE.
func (b *BlindIndexer) ComputeUnique(version int, column, normalized string) ([]byte, error) {
	key, ok := b.keys[version]
	if !ok {
		return nil, errors.New("crypto: unknown bidx key version")
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(column))
	mac.Write([]byte{0x00})
	mac.Write([]byte(normalized))
	return mac.Sum(nil), nil
}

// Normalization must be deterministic and go through a single path.
// Changing these rules requires bumping NormalizationVersion and
// backfilling every blind index.
const NormalizationVersion = 1

var nonDigit = regexp.MustCompile(`\D+`)

func NormEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// NormPhone normalizes to Indonesian E.164 so "0812..." and "+62812..."
// map to the same value.
func NormPhone(s string) string {
	digitsOnly := nonDigit.ReplaceAllString(s, "")
	switch {
	case strings.HasPrefix(digitsOnly, "62"):
	case strings.HasPrefix(digitsOnly, "0"):
		digitsOnly = "62" + strings.TrimPrefix(digitsOnly, "0")
	}
	return "+" + digitsOnly
}
