package masking

import "strings"

// Mask redacts part of a value for display, keeping just enough to be
// recognizable. It detects the value's shape itself, callers don't say
// what kind of value they're passing.
func Mask(value string) string {
	switch {
	case value == "":
		return value
	case strings.Contains(value, "@"):
		return maskEmail(value)
	case isDigitsOnly(value):
		return maskNumber(value)
	default:
		return maskText(value)
	}
}

// maskEmail keeps the domain fully visible, only the local part (before
// "@") is redacted.
func maskEmail(value string) string {
	at := strings.Index(value, "@")
	local, domain := value[:at], value[at:]
	r := []rune(local)
	n := len(r)
	if n <= 2 {
		return strings.Repeat("*", n) + domain
	}
	return string(r[0]) + strings.Repeat("*", n-2) + string(r[n-1]) + domain
}

// maskNumber keeps the last 3 characters, redacts the rest. Generic over
// any digit string, not specific to phone numbers.
func maskNumber(value string) string {
	r := []rune(value)
	n := len(r)
	if n <= 3 {
		return strings.Repeat("*", n)
	}
	return strings.Repeat("*", n-3) + string(r[n-3:])
}

// maskText keeps the first letter of each word, redacts the rest.
// Generic over any word-based text, not specific to people's names.
func maskText(value string) string {
	words := strings.Split(value, " ")
	for i, w := range words {
		r := []rune(w)
		if len(r) <= 1 {
			continue
		}
		words[i] = string(r[0]) + strings.Repeat("*", len(r)-1)
	}
	return strings.Join(words, " ")
}

// isDigitsOnly reports whether value is a normalized phone number: all
// digits, optionally starting with "+".
func isDigitsOnly(value string) bool {
	trimmed := strings.TrimPrefix(value, "+")
	if trimmed == "" {
		return false
	}
	for _, r := range trimmed {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
