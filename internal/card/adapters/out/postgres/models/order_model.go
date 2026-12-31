package models

import (
	"time"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
)

type CardOrderModel struct {
	ID                string     `db:"id"`
	UserID            string     `db:"user_id"`
	ProviderPaymentID *string    `db:"provider_payment_id"`
	Purpose           string     `db:"purpose"`
	AmountMinor       int64      `db:"amount_minor"`
	Status            string     `db:"status"`
	IdempotencyKey    string     `db:"idempotency_key"`
	CardID            *string    `db:"card_id"`
	CreatedAt         time.Time  `db:"created_at"`
	UpdatedAt         *time.Time `db:"updated_at"`
}

func (m CardOrderModel) ToDomain() (*domain.CardOrder, error) {
	providerPaymentID := ""
	if m.ProviderPaymentID != nil {
		providerPaymentID = *m.ProviderPaymentID
	}
	status, err := domain.ParseOrderStatus(m.Status)
	if err != nil {
		return nil, err
	}
	return domain.ReconstituteCardOrder(
		m.ID,
		m.UserID,
		providerPaymentID,
		domain.Purpose(m.Purpose),
		m.AmountMinor,
		status,
		m.IdempotencyKey,
		m.CardID,
		m.CreatedAt,
		m.UpdatedAt,
	)
}

func FromDomainOrder(order *domain.CardOrder) *CardOrderModel {
	updatedAt := order.UpdatedAt()
	if updatedAt == nil {
		createdAt := order.CreatedAt()
		updatedAt = &createdAt
	}
	var providerPaymentID *string
	if order.ProviderPaymentID() != "" {
		value := order.ProviderPaymentID()
		providerPaymentID = &value
	}
	return &CardOrderModel{
		ID:                order.ID(),
		UserID:            order.UserID(),
		ProviderPaymentID: providerPaymentID,
		Purpose:           order.Purpose().Value(),
		AmountMinor:       order.AmountMinor(),
		Status:            order.Status().Value(),
		IdempotencyKey:    order.IdempotencyKey(),
		CardID:            order.CardID(),
		CreatedAt:         order.CreatedAt(),
		UpdatedAt:         updatedAt,
	}
}
