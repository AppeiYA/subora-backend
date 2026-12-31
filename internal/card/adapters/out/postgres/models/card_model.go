package models

import (
	"time"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
)

type CardModel struct {
	ID             string     `db:"id"`
	UserID         string     `db:"user_id"`
	ProviderCardID string     `db:"provider_card_id"`
	Status         string     `db:"status"`
	Last4          *string    `db:"last4"`
	CreatedAt      time.Time  `db:"created_at"`
	UpdatedAt      *time.Time `db:"updated_at"`
}

func (m CardModel) ToDomain() (*domain.VirtualCard, error) {
	last4 := ""
	if m.Last4 != nil {
		last4 = *m.Last4
	}
	return domain.ReconstituteVirtualCard(
		m.ID,
		m.UserID,
		m.ProviderCardID,
		m.Status,
		last4,
		m.CreatedAt,
		m.UpdatedAt,
	)
}

func FromDomainCard(card *domain.VirtualCard) *CardModel {
	updatedAt := card.UpdatedAt()
	if updatedAt == nil {
		createdAt := card.CreatedAt()
		updatedAt = &createdAt
	}
	var last4 *string
	if card.Last4() != "" {
		value := card.Last4()
		last4 = &value
	}
	return &CardModel{
		ID:             card.ID(),
		UserID:         card.UserID(),
		ProviderCardID: card.ProviderCardID(),
		Status:         card.Status().Value(),
		Last4:          last4,
		CreatedAt:      card.CreatedAt(),
		UpdatedAt:      updatedAt,
	}
}
