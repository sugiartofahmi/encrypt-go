package masking

import "testing"

func TestMaskEmail(t *testing.T) {
	cases := map[string]string{
		"budi.santoso@example.com": "b**********o@example.com",
		"ab@example.com":           "**@example.com",
		"a@example.com":            "*@example.com",
	}
	for input, want := range cases {
		if got := Mask(input); got != want {
			t.Errorf("Mask(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestMaskNumber(t *testing.T) {
	cases := map[string]string{
		"+6281234567890": "***********890",
		"890":            "***",
		"89":             "**",
	}
	for input, want := range cases {
		if got := Mask(input); got != want {
			t.Errorf("Mask(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestMaskText(t *testing.T) {
	cases := map[string]string{
		"Budi Santoso": "B*** S******",
		"Budi":         "B***",
		"A Budi":       "A B***", // single-letter word left as-is
	}
	for input, want := range cases {
		if got := Mask(input); got != want {
			t.Errorf("Mask(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestMaskEmptyString(t *testing.T) {
	if got := Mask(""); got != "" {
		t.Errorf("Mask(\"\") = %q, want empty", got)
	}
}
