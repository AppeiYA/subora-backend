package domain

import (
	"time"

	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

var UserIDPrefix = "usr"

var (
	ErrInvalidID          = customerrors.NewInternalServerError("empty id in create user")
	ErrInactiveUser       = customerrors.NewUnauthorizedError("user is inactive")
	ErrEmailAlreadyExists = customerrors.NewConflictError("user with this email already exists")
)

type User struct {
	id           string
	name         *Name
	email        *shareddomain.Email
	passwordHash *PasswordHash
	status       Status
	createdAt    time.Time
	updatedAt    *time.Time
}

func NewUser(id, name string, email *shareddomain.Email, passwordHash *PasswordHash) (*User, error) {
	if id == "" {
		return nil, ErrInvalidID
	}
	if email == nil {
		return nil, shareddomain.ErrInvalidEmailFormat
	}
	if passwordHash == nil {
		return nil, ErrInvalidPasswordHash
	}

	validName, err := NewName(name)
	if err != nil {
		return nil, err
	}

	return &User{
		id:           id,
		name:         validName,
		email:        email,
		passwordHash: passwordHash,
		status:       ACTIVE,
		createdAt:    time.Now().UTC(),
	}, nil
}

func ReconstituteUser(id, name, email, passwordHash, status string, createdAt time.Time, updatedAt *time.Time) (*User, error) {
	if id == "" {
		return nil, ErrInvalidID
	}

	validName, err := NewName(name)
	if err != nil {
		return nil, err
	}

	emailAddr, err := shareddomain.NewEmail(email)
	if err != nil {
		return nil, err
	}

	password, err := NewPasswordHash(passwordHash)
	if err != nil {
		return nil, err
	}

	statusVal, err := NewStatus(status)
	if err != nil {
		return nil, err
	}

	return &User{
		id:           id,
		name:         validName,
		email:        emailAddr,
		passwordHash: password,
		status:       statusVal,
		createdAt:    createdAt,
		updatedAt:    updatedAt,
	}, nil
}

func (u *User) ID() string {
	return u.id
}

func (u *User) Name() *Name {
	return u.name
}

func (u *User) Email() *shareddomain.Email {
	return u.email
}

func (u *User) PasswordHash() *PasswordHash {
	return u.passwordHash
}

func (u *User) Status() Status {
	return u.status
}

func (u *User) CreatedAt() time.Time {
	return u.createdAt
}

func (u *User) UpdatedAt() *time.Time {
	return u.updatedAt
}

func (u *User) IsActive() bool {
	return u.status == ACTIVE
}
