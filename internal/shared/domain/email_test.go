package shareddomain

import (
	"errors"
	"testing"
)

func TestNewEmail(t *testing.T) {
	t.Parallel()

	valid, err := NewEmail("User@Example.COM")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if valid.Value() != "user@example.com" {
		t.Errorf("Value = %q, want lowercased address", valid.Value())
	}

	invalid := []string{"", "not-an-email", "user@localhost", " user@example.com", "user@example.com ", "user@example."}
	for _, value := range invalid {
		if _, err := NewEmail(value); !errors.Is(err, ErrInvalidEmailFormat) {
			t.Errorf("NewEmail(%q): expected ErrInvalidEmailFormat, got %v", value, err)
		}
	}
}
