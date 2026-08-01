package policy

// Column classification for `customers` PII, kept as code rather than a
// document that goes stale. columns_test.go enforces that every column in
// entities.CustomerEntity is registered here -- a new column with no
// classification fails the build instead of surfacing as an audit finding
// six months later.

type PDPClass string

const (
	NotPersonal PDPClass = "not-personal"
	General     PDPClass = "general"  // UU PDP Art. 4(3)
	Specific    PDPClass = "specific" // UU PDP Art. 4(2)
)

type Treatment string

const (
	Plaintext Treatment = "plaintext"
	Encrypted Treatment = "AE-randomized"    // AES-256-GCM, not indexable
	EncBlind  Treatment = "AE + blind-index" // + keyed HMAC, exact search
)

type Column struct {
	Table     string
	Name      string
	Class     PDPClass
	Treatment Treatment
	Queries   string // what query need justifies this treatment
	Unique    bool   // requires full MAC, cannot be truncated
	Leakage   string // knowingly accepted leakage
	Rationale string
}

// Registry is the single source of truth for the customer domain.
var Registry = []Column{
	{Table: "customers", Name: "id", Class: NotPersonal, Treatment: Plaintext,
		Queries: "PK, join", Leakage: "signup order, volume",
		Rationale: "Surrogate key (UUID). Also used as AAD to bind ciphertext to its row."},

	{Table: "customers", Name: "email", Class: General, Treatment: EncBlind, Unique: true,
		Queries:   "exact, dedup",
		Leakage:   "frequency pattern (same value -> same bidx); create endpoint becomes a membership oracle",
		Rationale: "Large but guessable domain. Blind index must be keyed -- unkeyed SHA-256 is brute-forceable."},

	{Table: "customers", Name: "phone", Class: General, Treatment: EncBlind,
		Queries:   "exact match only",
		Leakage:   "frequency pattern (same value -> same bidx)",
		Rationale: "Same reasoning as email: large but guessable domain, blind index must be keyed. Partial/prefix search is not supported -- it would need precomputed prefix tokens, which leak carrier-code distribution and add complexity not justified for this PoC."},

	{Table: "customers", Name: "full_name", Class: General, Treatment: Encrypted,
		Queries:   "none -- rejected by design",
		Leakage:   "approximate length",
		Rationale: "Name search is not supported. Trigram tokens would leak names via the skewed frequency of Indonesian trigrams -- effectively defeating the encryption."},

	{Table: "customers", Name: "address", Class: General, Treatment: Encrypted,
		Queries: "none", Leakage: "approximate length",
		Rationale: "Rarely searched. If region filtering is needed, add a derived plaintext province_code column instead of searching over ciphertext."},

	{Table: "customers", Name: "date_of_birth", Class: General, Treatment: Encrypted,
		Queries:   "none",
		Leakage:   "none",
		Rationale: "Range queries over ciphertext are only possible via OPE/ORE, which leaks order and is effectively equivalent to plaintext. Add a derived age_bucket column if filtering is needed (not implemented in this PoC)."},

	{Table: "customers", Name: "status", Class: NotPersonal, Treatment: Plaintext,
		Queries: "filter, index", Leakage: "account status",
		Rationale: "Low cardinality (active/inactive/etc). A blind index on a low-cardinality column is security theater -- frequency analysis reads it without the key."},

	{Table: "customers", Name: "created_at", Class: NotPersonal, Treatment: Plaintext,
		Queries:   "sort, pagination, retention",
		Leakage:   "signup time",
		Rationale: "MUST stay plaintext. Encrypting it breaks pagination and retention jobs for no privacy benefit."},
}

// AllowedPlaintext is used by schema tests to catch columns silently added
// without a classification.
func AllowedPlaintext(table, column string) bool {
	for _, c := range Registry {
		if c.Table == table && c.Name == column {
			return c.Treatment == Plaintext
		}
	}
	return false
}

func Lookup(table, column string) (Column, bool) {
	for _, c := range Registry {
		if c.Table == table && c.Name == column {
			return c, true
		}
	}
	return Column{}, false
}
