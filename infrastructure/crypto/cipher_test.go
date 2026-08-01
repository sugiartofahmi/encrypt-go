package crypto

import "testing"

func testDEK(id int64) *DEK {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i + int(id))
	}
	return &DEK{ID: id, Version: 1, raw: raw, subkeys: map[string][]byte{}}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	dek := testDEK(1)
	aad := []byte("customers|email|abc-123")
	plaintext := []byte("siti@example.com")

	ct, err := Encrypt(dek, "customers.email.enc", aad, plaintext)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	pt, err := Decrypt(dek, "customers.email.enc", aad, ct)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if string(pt) != string(plaintext) {
		t.Fatalf("round-trip mismatch: got %q want %q", pt, plaintext)
	}
}

func TestDecryptFailsOnAADMismatch(t *testing.T) {
	dek := testDEK(1)
	ct, err := Encrypt(dek, "customers.email.enc", []byte("customers|email|row-A"), []byte("secret"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	// AAD for a different row -- simulates an attacker copying ciphertext
	// from row A to row B via direct DB write access.
	if _, err := Decrypt(dek, "customers.email.enc", []byte("customers|email|row-B"), ct); err == nil {
		t.Fatal("expected decrypt to fail when AAD does not match the row it was bound to")
	}
}

func TestDecryptFailsOnTamperedCiphertext(t *testing.T) {
	dek := testDEK(1)
	aad := []byte("customers|email|abc-123")
	ct, err := Encrypt(dek, "customers.email.enc", aad, []byte("secret"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	tampered := append([]byte{}, ct...)
	tampered[len(tampered)-1] ^= 0xFF

	if _, err := Decrypt(dek, "customers.email.enc", aad, tampered); err == nil {
		t.Fatal("expected decrypt to fail on tampered ciphertext")
	}
}

func TestKeyIDOfMatchesEncryptingDEK(t *testing.T) {
	dek := testDEK(42)
	ct, err := Encrypt(dek, "customers.email.enc", []byte("aad"), []byte("secret"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	id, ok := KeyIDOf(ct)
	if !ok {
		t.Fatal("KeyIDOf: expected ok=true")
	}
	if id != 42 {
		t.Fatalf("KeyIDOf: got %d want 42", id)
	}
}

func TestDecryptRejectsMalformedCiphertext(t *testing.T) {
	dek := testDEK(1)
	if _, err := Decrypt(dek, "customers.email.enc", []byte("aad"), []byte("too short")); err != ErrBadCiphertext {
		t.Fatalf("expected ErrBadCiphertext, got %v", err)
	}
}
