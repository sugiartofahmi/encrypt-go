package repositories

import "github.com/google/uuid"

// customerAad binds ciphertext to its row + column so a copied ciphertext
// from another customer's row fails to decrypt.
func customerAad(column string, id uuid.UUID) []byte {
	return []byte("customers|" + column + "|" + id.String())
}

func customerPurpose(column string) string { return "customers." + column + ".enc" }

// customerScope: per-customer DEK so Shred(id) only kills this one row.
func customerScope(id uuid.UUID) string { return "customer:" + id.String() }
