package identitymocks

import (
	"github.com/AppeiYA/subora-backend/internal/identity/domain"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
)

var (
	DefaultID       = "usr-1234"
	DefaultName     = "Ada Lovelace"
	DefaultEmail    = "ada@example.com"
	DefaultPassword = "Password123$"
)

func ValidUser() *domain.User {
	email, _ := shareddomain.NewEmail(DefaultEmail)
	passwordHash, _ := domain.NewPasswordHash("$2a$10$hashed-password")

	user, _ := domain.NewUser(DefaultID, DefaultName, email, passwordHash)

	return user
}
