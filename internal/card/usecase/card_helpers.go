package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

// getOwnedCard loads a card scoped to its owner. A missing card, a row owned by
// another user or a mismatched row all return domain.ErrCardNotFound (404) so
// card existence is never leaked across users. Storage failures and invalid
// stored rows map to safe customerrors sentinels rather than raw driver errors.
func getOwnedCard(
	ctx context.Context,
	cards cardout.CardRepository,
	userID, cardID string,
) (*domain.VirtualCard, error) {
	card, err := cards.GetByID(ctx, userID, cardID)
	if err != nil {
		return nil, mapCardLookupError(ctx, cardID, err)
	}
	if card == nil {
		slog.ErrorContext(ctx, "card repository returned nil card without error",
			slog.String("card_id", cardID),
		)
		return nil, cardout.ErrStoredCardInvalid
	}
	if card.UserID() != userID || card.ID() != cardID {
		slog.ErrorContext(ctx, "card repository returned mismatched card",
			slog.String("card_id", cardID),
		)
		return nil, domain.ErrCardNotFound
	}
	if card.ProviderCardID() == "" {
		slog.ErrorContext(ctx, "stored virtual card has empty provider card id",
			slog.String("card_id", cardID),
		)
		return nil, cardout.ErrStoredCardInvalid
	}
	return card, nil
}

func mapCardLookupError(ctx context.Context, cardID string, err error) error {
	switch {
	case errors.Is(err, domain.ErrCardNotFound):
		return domain.ErrCardNotFound
	case errors.Is(err, cardout.ErrCardLookupFailed):
		return cardout.ErrCardLookupFailed
	case errors.Is(err, cardout.ErrStoredCardInvalid):
		return cardout.ErrStoredCardInvalid
	case errors.Is(err, cardout.ErrCardSyncFailed):
		return cardout.ErrCardSyncFailed
	default:
		slog.ErrorContext(ctx, "unexpected card lookup error",
			slog.String("card_id", cardID),
			slog.String("error.message", err.Error()),
		)
		return cardout.ErrCardLookupFailed
	}
}

// updateCardState persists local status/last4 changes and never swallows a
// failed write. Missing rows remain 404; write failures become ErrCardSyncFailed.
func updateCardState(
	ctx context.Context,
	cards cardout.CardRepository,
	card *domain.VirtualCard,
) error {
	if card == nil {
		return cardout.ErrStoredCardInvalid
	}
	if err := cards.Update(ctx, card); err != nil {
		switch {
		case errors.Is(err, domain.ErrCardNotFound):
			return domain.ErrCardNotFound
		case errors.Is(err, cardout.ErrCardSyncFailed):
			return cardout.ErrCardSyncFailed
		case errors.Is(err, cardout.ErrStoredCardInvalid):
			return cardout.ErrStoredCardInvalid
		default:
			slog.ErrorContext(ctx, "failed to sync virtual card to storage",
				slog.String("card_id", card.ID()),
				slog.String("error.message", err.Error()),
			)
			return cardout.ErrCardSyncFailed
		}
	}
	return nil
}

// failAndSaveCard marks a card failed after the provider confirmed it does not
// exist. Unlike the previous best-effort write, a failed save is surfaced to
// the caller instead of returning a misleading 200 with unpersisted state.
func failAndSaveCard(
	ctx context.Context,
	cards cardout.CardRepository,
	card *domain.VirtualCard,
) error {
	if card == nil {
		return cardout.ErrStoredCardInvalid
	}
	if err := card.Fail(); err != nil {
		return cardout.ErrStoredCardInvalid
	}
	return updateCardState(ctx, cards, card)
}

// refreshCard reads the live card from the provider and stores status and
// last4 changes locally. It returns the provider view, including live balance.
//
// Every provider field is validated before card is mutated, so a malformed or
// mismatched provider payload never partially updates the card or writes bad
// state to storage. A nil providerCard with a nil error is also rejected.
func refreshCard(
	ctx context.Context,
	provider cardout.CardProvider,
	cards cardout.CardRepository,
	card *domain.VirtualCard,
) (*cardout.ProviderCard, error) {
	return syncCard(ctx, provider, cards, card, true)
}

// syncCardLast4 fetches the live card to store last4 locally without changing
// local lifecycle status. Used right after issuance, where status is governed
// by the issue freeze step and the provider may still report activation_pending
// (and omit last4 until activation completes).
func syncCardLast4(
	ctx context.Context,
	provider cardout.CardProvider,
	cards cardout.CardRepository,
	card *domain.VirtualCard,
) error {
	_, err := syncCard(ctx, provider, cards, card, false)
	return err
}

func syncCard(
	ctx context.Context,
	provider cardout.CardProvider,
	cards cardout.CardRepository,
	card *domain.VirtualCard,
	syncStatus bool,
) (*cardout.ProviderCard, error) {
	if card == nil || card.ID() == "" || card.ProviderCardID() == "" {
		slog.ErrorContext(ctx, "cannot refresh card without valid local identifiers")
		return nil, cardout.ErrStoredCardInvalid
	}

	providerCard, err := provider.GetCard(ctx, card.ProviderCardID())
	if err != nil {
		return nil, sanitizeProviderError(ctx, card.ID(), err)
	}
	if providerCard == nil {
		slog.ErrorContext(ctx, "card provider returned nil card without error",
			slog.String("card_id", card.ID()),
		)
		return nil, cardout.ErrProviderInvalidResponse
	}
	if providerCard.ProviderCardID == "" || providerCard.ProviderCardID != card.ProviderCardID() {
		slog.ErrorContext(ctx, "card provider returned mismatched provider card id",
			slog.String("card_id", card.ID()),
		)
		return nil, cardout.ErrProviderInvalidResponse
	}
	status, err := domain.ParseStatus(providerCard.Status)
	if err != nil {
		slog.ErrorContext(ctx, "card provider returned unsupported card status",
			slog.String("card_id", card.ID()),
		)
		return nil, cardout.ErrProviderInvalidResponse
	}
	if providerCard.Last4 != "" && !domain.IsValidLast4(providerCard.Last4) {
		slog.ErrorContext(ctx, "card provider returned invalid last4",
			slog.String("card_id", card.ID()),
		)
		return nil, cardout.ErrProviderInvalidResponse
	}

	changed := false
	if syncStatus && status != card.Status() {
		if err := card.SyncStatus(status); err != nil {
			return nil, cardout.ErrProviderInvalidResponse
		}
		changed = true
	}
	if providerCard.Last4 != "" && providerCard.Last4 != card.Last4() {
		if err := card.SetLast4(providerCard.Last4); err != nil {
			return nil, cardout.ErrProviderInvalidResponse
		}
		changed = true
	}
	if changed {
		if err := updateCardState(ctx, cards, card); err != nil {
			return nil, err
		}
	}
	return providerCard, nil
}

// sanitizeProviderError guarantees that only known static, client-safe errors
// (or fixed-message Retry-After errors) leave a card usecase for a provider
// failure. Raw provider errors, wrapped upstream bodies, custom 500 errors and
// arbitrary CustomError messages are collapsed to ErrProviderUnavailable.
func sanitizeProviderError(ctx context.Context, cardID string, err error) error {
	if err == nil {
		return nil
	}

	var passthrough *customerrors.CustomError
	switch {
	case errors.Is(err, cardout.ErrProviderCardNotFound):
		passthrough = cardout.ErrProviderCardNotFound
	case errors.Is(err, cardout.ErrProviderInvalidResponse):
		passthrough = cardout.ErrProviderInvalidResponse
	case errors.Is(err, cardout.ErrProviderUnavailable):
		passthrough = cardout.ErrProviderUnavailable
	case errors.Is(err, cardout.ErrProviderTimeout):
		passthrough = cardout.ErrProviderTimeout
	case errors.Is(err, cardout.ErrProviderBusy):
		passthrough = cardout.ErrProviderBusy
	case errors.Is(err, cardout.ErrProviderRateLimited):
		passthrough = cardout.ErrProviderRateLimited
	case errors.Is(err, cardout.ErrProviderInsufficientBalance):
		passthrough = cardout.ErrProviderInsufficientBalance
	case errors.Is(err, cardout.ErrProviderConflict):
		passthrough = cardout.ErrProviderConflict
	case errors.Is(err, cardout.ErrProviderCardNotReady):
		passthrough = cardout.ErrProviderCardNotReady
	case errors.Is(err, cardout.ErrProviderCardNotActive):
		passthrough = cardout.ErrProviderCardNotActive
	}
	if passthrough != nil {
		if passthrough.Code >= http.StatusInternalServerError || passthrough.Code == http.StatusTooManyRequests {
			// Log only the static sentinel message, never a wrapped raw error.
			slog.WarnContext(ctx, "card provider read failed",
				slog.String("card_id", cardID),
				slog.String("reason", passthrough.Message),
			)
		}
		return passthrough
	}

	var customErr *customerrors.CustomError
	if errors.As(err, &customErr) {
		if customErr.RetryAfterSeconds > 0 {
			switch customErr.Code {
			case http.StatusTooManyRequests:
				return customerrors.NewRetryAfterError("card provider rate limit reached", http.StatusTooManyRequests, customErr.RetryAfterSeconds)
			case http.StatusServiceUnavailable:
				return customerrors.NewRetryAfterError("card provider is busy, try again later", http.StatusServiceUnavailable, customErr.RetryAfterSeconds)
			}
		}
		slog.ErrorContext(ctx, "unexpected custom error from card provider",
			slog.String("card_id", cardID),
			slog.Int("provider_error_code", customErr.Code),
			slog.String("error.type", fmt.Sprintf("%T", err)),
		)
		return cardout.ErrProviderUnavailable
	}

	slog.ErrorContext(ctx, "unexpected error from card provider",
		slog.String("card_id", cardID),
		slog.String("error.type", fmt.Sprintf("%T", err)),
	)
	return cardout.ErrProviderUnavailable
}

func cardStateKey(card *domain.VirtualCard) string {
	if card.UpdatedAt() != nil {
		return card.UpdatedAt().UTC().Format("20060102150405.000000000")
	}
	return card.CreatedAt().UTC().Format("20060102150405.000000000")
}
