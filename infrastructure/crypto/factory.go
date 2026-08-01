package crypto

import (
	"encoding/hex"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"go-service/infrastructure/config"
)

// NewFromConfig wires KMS + DEK provider + blind indexer once at boot.
//
// It exits the process (log.Fatal) if LocalKMS is used while
// APP_ENV=production. That's not a formality: a KEK living in the app
// process memory breaks the entire threat model this package defends
// against (DBA can't read data, a stolen dump stays safe). Swap in a real
// KMS (AWS KMS / Vault Transit) before go-live.
func NewFromConfig(db *gorm.DB) (*Provider, *BlindIndexer) {
	kms := newKMS()

	store := NewGormKeyStore(db)
	provider := NewProvider(kms, store, 10*time.Minute)

	bidxKeys, err := parseBidxKeys(config.BidxKeysRaw)
	if err != nil {
		log.Fatalf("crypto: %v", err)
	}
	bidx, err := NewBlindIndexer(bidxKeys, config.BidxActiveVersion, 0)
	if err != nil {
		log.Fatalf("crypto: %v", err)
	}

	log.Println("crypto provider initialized (kms=" + strings.ToLower(config.KmsProvider) + ")")
	return provider, bidx
}

func newKMS() KMS {
	provider := strings.ToLower(config.KmsProvider)
	if provider != "local" {
		log.Fatalf("crypto: KMS provider %q is not supported in this PoC (only 'local')", provider)
	}
	if config.AppEnv == "production" {
		log.Fatal("crypto: KMS 'local' is forbidden in production -- configure AWS KMS/Vault Transit before go-live")
	}
	kek, err := hex.DecodeString(config.LocalKekHex)
	if err != nil || len(kek) != KeySize {
		log.Fatal("crypto: LOCAL_KEK_HEX must be 32 bytes of hex")
	}
	kms, err := NewLocalKMS(kek, "dev")
	if err != nil {
		log.Fatalf("crypto: %v", err)
	}
	return kms
}

// parseBidxKeys reads "version:hex64,version:hex64" -- multiple versions
// coexist during a bidx rotation.
func parseBidxKeys(raw string) (map[int][]byte, error) {
	keys := map[int][]byte{}
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, ":", 2)
		if len(kv) != 2 {
			return nil, fmt.Errorf("BIDX_KEYS malformed entry: %q", part)
		}
		v, err := strconv.Atoi(kv[0])
		if err != nil {
			return nil, fmt.Errorf("BIDX_KEYS invalid version: %w", err)
		}
		key, err := hex.DecodeString(kv[1])
		if err != nil || len(key) != KeySize {
			return nil, fmt.Errorf("BIDX_KEYS version %d must be 32 bytes of hex", v)
		}
		keys[v] = key
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("BIDX_KEYS is empty")
	}
	return keys, nil
}
