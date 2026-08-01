package crypto

import "testing"

func testBidx(t *testing.T) *BlindIndexer {
	t.Helper()
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	b, err := NewBlindIndexer(map[int][]byte{1: key}, 1, 0)
	if err != nil {
		t.Fatalf("NewBlindIndexer: %v", err)
	}
	return b
}

func TestComputeIsDeterministic(t *testing.T) {
	b := testBidx(t)
	a, err := b.Compute(1, "customers.email", "siti@example.com")
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	c, err := b.Compute(1, "customers.email", "siti@example.com")
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if string(a) != string(c) {
		t.Fatal("Compute must be deterministic for the same input")
	}
}

func TestComputeDiffersByColumn(t *testing.T) {
	b := testBidx(t)
	email, _ := b.Compute(1, "customers.email", "081234567890")
	phone, _ := b.Compute(1, "customers.phone", "081234567890")
	if string(email) == string(phone) {
		t.Fatal("same value under different columns must not produce the same blind index -- otherwise a compromise of one column correlates to another")
	}
}

func TestComputeUniqueIsFullLength(t *testing.T) {
	key := make([]byte, 32)
	// truncate=8, but ComputeUnique must still return the full MAC --
	// truncation for k-anonymity collides with UNIQUE.
	b, err := NewBlindIndexer(map[int][]byte{1: key}, 1, 8)
	if err != nil {
		t.Fatalf("NewBlindIndexer: %v", err)
	}
	full, err := b.ComputeUnique(1, "customers.email", "siti@example.com")
	if err != nil {
		t.Fatalf("ComputeUnique: %v", err)
	}
	if len(full) != 32 {
		t.Fatalf("ComputeUnique must always return full 32-byte MAC, got %d bytes", len(full))
	}
	truncated, _ := b.Compute(1, "customers.email", "siti@example.com")
	if len(truncated) != 8 {
		t.Fatalf("Compute should honor truncate=8, got %d bytes", len(truncated))
	}
}

func TestNormPhoneUnifiesLocalAndE164(t *testing.T) {
	local := NormPhone("081234567890")
	intl := NormPhone("+6281234567890")
	if local != intl {
		t.Fatalf("NormPhone must unify 0-prefixed and +62-prefixed input: %q vs %q", local, intl)
	}
}

func TestNormEmailTrimsAndLowercases(t *testing.T) {
	if got := NormEmail("  SITI@Example.COM  "); got != "siti@example.com" {
		t.Fatalf("NormEmail: got %q", got)
	}
}
