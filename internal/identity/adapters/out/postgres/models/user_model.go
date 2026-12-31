package models

import (
	"time"

	"github.com/AppeiYA/subora-backend/internal/identity/domain"
)

type UserModel struct {
	ID           string     `db:"id"`
	Name         string     `db:"name"`
	Email        string     `db:"email"`
	PasswordHash string     `db:"password_hash"`
	Status       string     `db:"status"`
	CreatedAt    time.Time  `db:"created_at"`
	UpdatedAt    *time.Time `db:"updated_at"`
}

func (m UserModel) ToDomain() (*domain.User, error) {
	return domain.ReconstituteUser(
		m.ID,
		m.Name,
		m.Email,
		m.PasswordHash,
		m.Status,
		m.CreatedAt,
		m.UpdatedAt,
	)
}

func FromDomain(user *domain.User) *UserModel {
	return &UserModel{
		ID:           user.ID(),
		Name:         user.Name().Value(),
		Email:        user.Email().Value(),
		PasswordHash: user.PasswordHash().Value(),
		Status:       user.Status().Value(),
		CreatedAt:    user.CreatedAt(),
		UpdatedAt:    user.UpdatedAt(),
	}
}
