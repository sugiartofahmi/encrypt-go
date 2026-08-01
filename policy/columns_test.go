package policy

import (
	"reflect"
	"strings"
	"testing"

	"go-service/entities"
)

// TestRegistryCoversAllCustomerColumns is a compliance-evidence test: a
// column added to CustomerEntity without a Registry entry fails here
// instead of becoming an audit finding later.
func TestRegistryCoversAllCustomerColumns(t *testing.T) {
	typ := reflect.TypeFor[entities.CustomerEntity]()
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		col, ok := gormColumn(field)
		if !ok {
			continue // gorm:"-" -- transient plaintext field, not a DB column
		}
		logical := logicalColumn(col)
		if logical == "" {
			continue // crypto infrastructure column (blind index/versioning/key id/updated_at)
		}
		if _, ok := Lookup("customers", logical); !ok {
			t.Errorf("column customers.%s (field %s) is not registered in policy.Registry", col, field.Name)
		}
	}
}

// TestEncryptedColumnsHaveEncryptedField is the inverse check: the
// registry can't claim a column is encrypted if its _encrypted field
// doesn't exist.
func TestEncryptedColumnsHaveEncryptedField(t *testing.T) {
	typ := reflect.TypeFor[entities.CustomerEntity]()
	dbColumns := map[string]bool{}
	for i := 0; i < typ.NumField(); i++ {
		if col, ok := gormColumn(typ.Field(i)); ok {
			dbColumns[col] = true
		}
	}
	for _, c := range Registry {
		if c.Table != "customers" {
			continue
		}
		if c.Treatment == Plaintext {
			continue
		}
		if !dbColumns[c.Name+"_encrypted"] {
			t.Errorf("policy.Registry claims %s.%s is encrypted (%s), but CustomerEntity has no %s_encrypted field",
				c.Table, c.Name, c.Treatment, c.Name)
		}
	}
}

func gormColumn(f reflect.StructField) (string, bool) {
	tag := f.Tag.Get("gorm")
	if tag == "-" {
		return "", false
	}
	for part := range strings.SplitSeq(tag, ";") {
		if rest, ok := strings.CutPrefix(part, "column:"); ok {
			return rest, true
		}
	}
	return toSnakeCase(f.Name), true
}

// logicalColumn maps an on-disk column to its Registry name. Returns ""
// for crypto infrastructure columns that don't need their own UU PDP
// classification -- they're already covered via their `_encrypted` column.
func logicalColumn(col string) string {
	switch col {
	case "encryption_key_id", "blind_index_version", "normalization_version", "updated_at":
		return ""
	}
	if strings.HasSuffix(col, "_blind_index_next") || strings.HasSuffix(col, "_blind_index") {
		return ""
	}
	return strings.TrimSuffix(col, "_encrypted")
}

func toSnakeCase(s string) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte('_')
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}
