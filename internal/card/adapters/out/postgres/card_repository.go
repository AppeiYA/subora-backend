package cardpostgres

import (
	"context"
	"log/slog"

	"github.com/AppeiYA/subora-backend/internal/card/adapters/out/postgres/models"
	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
)

type CardRepository struct {
	repository db.Repository
}

func NewCardRepository(repository db.Repository) *CardRepository {
	return &CardRepository{repository: repository}
}

var _ cardout.CardRepository = (*CardRepository)(nil)

const saveCardQuery = `
	INSERT INTO virtual_cards (id, user_id, provider_card_id, status, last4, created_at, updated_at)
	VALUES (:id, :user_id, :provider_card_id, :status, :last4, :created_at, :updated_at)
`

func (r *CardRepository) Save(ctx context.Context, card *domain.VirtualCard) error {
	if card == nil {
		return cardout.ErrStoredCardInvalid
	}
	if _, err := r.repository.Executor(ctx).NamedExecContext(ctx, saveCardQuery, models.FromDomainCard(card)); err != nil {
		// virtual_cards stores no PAN, CVV or secrets, so driver error messages
		// are safe in server logs; clients only ever receive ErrCardSyncFailed.
		slog.ErrorContext(ctx, "failed to save virtual card",
			slog.String("card_id", card.ID()),
			slog.String("error.message", err.Error()),
		)
		return cardout.ErrCardSyncFailed
	}
	return nil
}

const updateCardQuery = `
	UPDATE virtual_cards
	SET status = :status, last4 = :last4, updated_at = :updated_at
	WHERE id = :id AND user_id = :user_id
`

func (r *CardRepository) Update(ctx context.Context, card *domain.VirtualCard) error {
	if card == nil {
		return cardout.ErrStoredCardInvalid
	}
	result, err := r.repository.Executor(ctx).NamedExecContext(ctx, updateCardQuery, models.FromDomainCard(card))
	if err != nil {
		slog.ErrorContext(ctx, "failed to update virtual card",
			slog.String("card_id", card.ID()),
			slog.String("error.message", err.Error()),
		)
		return cardout.ErrCardSyncFailed
	}
	affected, err := result.RowsAffected()
	if err != nil {
		slog.ErrorContext(ctx, "failed to read virtual card update row count",
			slog.String("card_id", card.ID()),
			slog.String("error.message", err.Error()),
		)
		return cardout.ErrCardSyncFailed
	}
	if affected == 0 {
		return domain.ErrCardNotFound
	}
	return nil
}

const getCardByIDQuery = `
	SELECT id, user_id, provider_card_id, status, last4, created_at, updated_at
	FROM virtual_cards
	WHERE id = $1 AND user_id = $2
`

func (r *CardRepository) GetByID(ctx context.Context, userID, id string) (*domain.VirtualCard, error) {
	var row models.CardModel
	if err := r.repository.Executor(ctx).GetContext(ctx, &row, getCardByIDQuery, id, userID); err != nil {
		if db.IsNotFound(err) {
			return nil, domain.ErrCardNotFound
		}
		slog.ErrorContext(ctx, "failed to load virtual card by id",
			slog.String("card_id", id),
			slog.String("user_id", userID),
			slog.String("error.message", err.Error()),
		)
		return nil, cardout.ErrCardLookupFailed
	}
	card, err := row.ToDomain()
	if err != nil {
		slog.ErrorContext(ctx, "stored virtual card is invalid",
			slog.String("card_id", id),
			slog.String("error.message", err.Error()),
		)
		return nil, cardout.ErrStoredCardInvalid
	}
	if card.UserID() != userID {
		return nil, domain.ErrCardNotFound
	}
	return card, nil
}

const getCardByProviderIDQuery = `
	SELECT id, user_id, provider_card_id, status, last4, created_at, updated_at
	FROM virtual_cards
	WHERE provider_card_id = $1
`

func (r *CardRepository) GetByProviderCardID(ctx context.Context, providerCardID string) (*domain.VirtualCard, error) {
	var row models.CardModel
	if err := r.repository.Executor(ctx).GetContext(ctx, &row, getCardByProviderIDQuery, providerCardID); err != nil {
		if db.IsNotFound(err) {
			return nil, domain.ErrCardNotFound
		}
		slog.ErrorContext(ctx, "failed to load virtual card by provider card id",
			slog.String("error.message", err.Error()),
		)
		return nil, cardout.ErrCardLookupFailed
	}
	card, err := row.ToDomain()
	if err != nil {
		slog.ErrorContext(ctx, "stored virtual card is invalid",
			slog.String("card_id", row.ID),
			slog.String("error.message", err.Error()),
		)
		return nil, cardout.ErrStoredCardInvalid
	}
	return card, nil
}

const listCardsByUserIDQuery = `
	SELECT id, user_id, provider_card_id, status, last4, created_at, updated_at
	FROM virtual_cards
	WHERE user_id = $1
	ORDER BY created_at DESC, id DESC
`

func (r *CardRepository) ListByUserID(ctx context.Context, userID string) ([]*domain.VirtualCard, error) {
	var rows []models.CardModel
	if err := r.repository.Executor(ctx).SelectContext(ctx, &rows, listCardsByUserIDQuery, userID); err != nil {
		slog.ErrorContext(ctx, "failed to list virtual cards by user",
			slog.String("user_id", userID),
			slog.String("error.message", err.Error()),
		)
		return nil, cardout.ErrCardLookupFailed
	}
	cards := make([]*domain.VirtualCard, 0, len(rows))
	for _, row := range rows {
		card, err := row.ToDomain()
		if err != nil {
			slog.ErrorContext(ctx, "stored virtual card is invalid",
				slog.String("card_id", row.ID),
				slog.String("error.message", err.Error()),
			)
			return nil, cardout.ErrStoredCardInvalid
		}
		if card.UserID() != userID {
			continue
		}
		cards = append(cards, card)
	}
	return cards, nil
}
