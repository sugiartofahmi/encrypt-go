package config

// Get (not GetRequired) is used deliberately: strict validation (hex
// length, format) happens in infrastructure/crypto/factory.go with a
// clear error message -- GetRequired would just return "<KEY>-not-set" on
// a missing env var, which passes as fake "hex" instead of failing fast.
var (
	KmsProvider       = Get("KMS_PROVIDER", "local")
	LocalKekHex       = Get("LOCAL_KEK_HEX", "")
	BidxKeysRaw       = Get("BIDX_KEYS", "")
	BidxActiveVersion = stringToInt(Get("BIDX_ACTIVE", "1"))
)
