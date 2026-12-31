package domain

import (
	"errors"
	"strings"
	"testing"

	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
)

func validEmail(t *testing.T) *shareddomain.Email {
	t.Helper()
	email, err := shareddomain.NewEmail("user@example.com")
	if err != nil {
		t.Fatalf("NewEmail: %v", err)
	}
	return email
}

func validHash(t *testing.T) *PasswordHash {
	t.Helper()
	hash, err := NewPasswordHash("$2a$10$hash")
	if err != nil {
		t.Fatalf("NewPasswordHash: %v", err)
	}
	return hash
}

func TestNewUser(t *testing.T) {
	t.Parallel()

	user, err := NewUser("usr-1", "Ada Lovelace", validEmail(t), validHash(t))
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if user.ID() != "usr-1" {
		t.Errorf("ID = %q, want usr-1", user.ID())
	}
	if user.Name().Value() != "Ada Lovelace" {
		t.Errorf("Name = %q, want Ada Lovelace", user.Name().Value())
	}
	if user.Status() != ACTIVE {
		t.Errorf("Status = %q, want active", user.Status())
	}
	if !user.IsActive() {
		t.Error("expected new user to be active")
	}
}

func TestNewUser_Validation(t *testing.T) {
	t.Parallel()

	email := validEmail(t)
	hash := validHash(t)

	tests := []struct {
		name        string
		id          string
		userName    string
		email       *shareddomain.Email
		hash        *PasswordHash
		expectedErr error
	}{
		{"empty id", "", "Ada Lovelace", email, hash, ErrInvalidID},
		{"empty name", "usr-1", "", email, hash, ErrNameRequired},
		{"blank name", "usr-1", "   ", email, hash, ErrNameRequired},
		{"short name", "usr-1", "A", email, hash, ErrNameTooShort},
		{"long name", "usr-1", strings.Repeat("a", 101), email, hash, ErrNameTooLong},
		{"nil email", "usr-1", "Ada Lovelace", nil, hash, shareddomain.ErrInvalidEmailFormat},
		{"nil hash", "usr-1", "Ada Lovelace", email, nil, ErrInvalidPasswordHash},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewUser(tt.id, tt.userName, tt.email, tt.hash)
			if !errors.Is(err, tt.expectedErr) {
				t.Fatalf("expected %v, got %v", tt.expectedErr, err)
			}
		})
	}
}

func TestName_TrimsWhitespace(t *testing.T) {
	t.Parallel()

	name, err := NewName("  Ada Lovelace  ")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if name.Value() != "Ada Lovelace" {
		t.Errorf("Value = %q, want trimmed name", name.Value())
	}
}

func TestNewPassword(t *testing.T) {
	t.Parallel()

	if _, err := NewPassword("Password123$"); err != nil {
		t.Fatalf("expected valid password, got %v", err)
	}

	tests := []struct {
		name        string
		password    string
		expectedErr error
	}{
		{"empty", "", ErrPasswordIsRequired},
		{"too short", "Pass1!", ErrInvalidPassword},
		{"missing uppercase", "password123$", ErrInvalidPassword},
		{"missing lowercase", "PASSWORD123$", ErrInvalidPassword},
		{"missing digit", "Password$$$", ErrInvalidPassword},
		{"missing special", "Password1234", ErrInvalidPassword},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewPassword(tt.password)
			if !errors.Is(err, tt.expectedErr) {
				t.Fatalf("expected %v, got %v", tt.expectedErr, err)
			}
		})
	}
}

func TestNewPassword_AcceptsAnyPunctuationOrSymbol(t *testing.T) {
	t.Parallel()

	valid := []string{
		"Pass-word1",
		"Pass_word1",
		"Pass.word1",
		"Pass+word1",
		"Pass=word1",
		"Pass~word1",
		"Pass#word1",
		"Pass(word1)",
		"Pass€word1",
	}
	for _, password := range valid {
		if _, err := NewPassword(password); err != nil {
			t.Errorf("NewPassword(%q): expected valid password, got %v", password, err)
		}
	}

	if _, err := NewPassword("Pass word1"); !errors.Is(err, ErrInvalidPassword) {
		t.Errorf("password with only a space as special character: expected ErrInvalidPassword, got %v", err)
	}
}

func TestReconstituteUser_InvalidStatus(t *testing.T) {
	t.Parallel()

	_, err := ReconstituteUser("usr-1", "Ada Lovelace", "user@example.com", "$2a$10$hash", "banned", now(), nil)
	if !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected ErrInvalidStatus, got %v", err)
	}
}
