package cardpostgres

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/card/adapters/out/postgres/models"
	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
)

type CardOrderRepository struct {
	repository db.Repository
}

func NewCardOrderRepository(repository db.Repository) *CardOrderRepository {
	return &CardOrderRepository{repository: repository}
}

var _ cardout.CardOrderRepository = (*CardOrderRepository)(nil)

const saveOrderQuery = `
	INSERT INTO card_orders (
		id, user_id, provider_payment_id, purpose, amount_minor, status,
		idempotency_key, card_id, created_at, updated_at
	)
	VALUES (
		:id, :user_id, :provider_payment_id, :purpose, :amount_minor, :status,
		:idempotency_key, :card_id, :created_at, :updated_at
	)
`

func (r *CardOrderRepository) Save(ctx context.Context, order *domain.CardOrder) error {
	_, err := r.repository.Executor(ctx).NamedExecContext(ctx, saveOrderQuery, models.FromDomainOrder(order))
	return err
}

const updateOrderQuery = `
	UPDATE card_orders
	SET provider_payment_id = :provider_payment_id,
	    status = :status,
	    card_id = :card_id,
	    updated_at = :updated_at
	WHERE id = :id AND user_id = :user_id
`

func (r *CardOrderRepository) Update(ctx context.Context, order *domain.CardOrder) error {
	result, err := r.repository.Executor(ctx).NamedExecContext(ctx, updateOrderQuery, models.FromDomainOrder(order))
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return domain.ErrOrderNotFound
	}
	return nil
}

const getOrderByIDQuery = `
	SELECT id, user_id, provider_payment_id, purpose, amount_minor, status,
	       idempotency_key, card_id, created_at, updated_at
	FROM card_orders
	WHERE id = $1 AND user_id = $2
`

func (r *CardOrderRepository) GetByID(ctx context.Context, userID, id string) (*domain.CardOrder, error) {
	var row models.CardOrderModel
	if err := r.repository.Executor(ctx).GetContext(ctx, &row, getOrderByIDQuery, id, userID); err != nil {
		if db.IsNotFound(err) {
			return nil, domain.ErrOrderNotFound
		}
		return nil, err
	}
	return row.ToDomain()
}

const getOrderByProviderPaymentIDQuery = `
	SELECT id, user_id, provider_payment_id, purpose, amount_minor, status,
	       idempotency_key, card_id, created_at, updated_at
	FROM card_orders
	WHERE provider_payment_id = $1
`

func (r *CardOrderRepository) GetByProviderPaymentID(ctx context.Context, providerPaymentID string) (*domain.CardOrder, error) {
	var row models.CardOrderModel
	if err := r.repository.Executor(ctx).GetContext(ctx, &row, getOrderByProviderPaymentIDQuery, providerPaymentID); err != nil {
		if db.IsNotFound(err) {
			return nil, domain.ErrOrderNotFound
		}
		return nil, err
	}
	return row.ToDomain()
}
