package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

var ErrCardNotFrozen = customerrors.NewConflictError("card is not frozen")

type GetPricingUsecase struct {
	provider cardout.CardProvider
}

func NewGetPricingUsecase(provider cardout.CardProvider) *GetPricingUsecase {
	return &GetPricingUsecase{provider: provider}
}

func (u *GetPricingUsecase) Execute(ctx context.Context) (*cardin.PricingResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pricing, err := u.provider.Pricing(ctx)
	if err != nil {
		return nil, err
	}
	return &cardin.PricingResponse{
		OnlineCard: cardin.OnlinePricingResponse{
			CardIssueMinor:     pricing.OnlineCard.CardIssueMinor,
			TopupFeePercent:    pricing.OnlineCard.TopupFeePercent,
			TopupFixedFeeMinor: pricing.OnlineCard.TopupFixedFeeMinor,
			TopupMinMinor:      pricing.OnlineCard.TopupMinMinor,
		},
	}, nil
}

type ListCardsUsecase struct {
	provider cardout.CardProvider
	cards    cardout.CardRepository
}

func NewListCardsUsecase(provider cardout.CardProvider, cards cardout.CardRepository) *ListCardsUsecase {
	return &ListCardsUsecase{provider: provider, cards: cards}
}

func (u *ListCardsUsecase) Execute(ctx context.Context, req cardin.ListCardsRequest) ([]cardin.CardResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}
	cards, err := u.cards.ListByUserID(ctx, req.UserID)
	if err != nil {
		if errors.Is(err, cardout.ErrCardLookupFailed) {
			return nil, cardout.ErrCardLookupFailed
		}
		if errors.Is(err, cardout.ErrStoredCardInvalid) {
			return nil, cardout.ErrStoredCardInvalid
		}
		slog.ErrorContext(ctx, "unexpected card list error",
			slog.String("user_id", req.UserID),
			slog.String("error.message", err.Error()),
		)
		return nil, cardout.ErrCardLookupFailed
	}

	items := make([]cardin.CardResponse, 0, len(cards))
	for _, card := range cards {
		if card == nil {
			slog.ErrorContext(ctx, "card list contained nil card")
			return nil, cardout.ErrStoredCardInvalid
		}
		if card.UserID() != req.UserID {
			continue
		}
		if card.Status() == domain.StatusFailed || card.Status() == domain.StatusClosed {
			items = append(items, toCardResponse(card, 0))
			continue
		}
		if card.ProviderCardID() == "" {
			slog.ErrorContext(ctx, "stored virtual card has empty provider card id",
				slog.String("card_id", card.ID()),
			)
			return nil, cardout.ErrStoredCardInvalid
		}
		providerCard, err := refreshCard(ctx, u.provider, u.cards, card)
		if err != nil {
			if errors.Is(err, cardout.ErrProviderCardNotFound) {
				if failErr := failAndSaveCard(ctx, u.cards, card); failErr != nil {
					return nil, failErr
				}
				items = append(items, toCardResponse(card, 0))
				continue
			}
			return nil, err
		}
		items = append(items, toCardResponse(card, providerCard.BalanceMinor))
	}
	return items, nil
}

type GetCardUsecase struct {
	provider cardout.CardProvider
	cards    cardout.CardRepository
}

func NewGetCardUsecase(provider cardout.CardProvider, cards cardout.CardRepository) *GetCardUsecase {
	return &GetCardUsecase{provider: provider, cards: cards}
}

func (u *GetCardUsecase) Execute(ctx context.Context, req cardin.GetCardRequest) (*cardin.CardResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}
	card, err := getOwnedCard(ctx, u.cards, req.UserID, req.CardID)
	if err != nil {
		return nil, err
	}
	if card.Status() == domain.StatusFailed || card.Status() == domain.StatusClosed {
		resp := toCardResponse(card, 0)
		return &resp, nil
	}
	providerCard, err := refreshCard(ctx, u.provider, u.cards, card)
	if err != nil {
		if errors.Is(err, cardout.ErrProviderCardNotFound) {
			if failErr := failAndSaveCard(ctx, u.cards, card); failErr != nil {
				return nil, failErr
			}
			resp := toCardResponse(card, 0)
			return &resp, nil
		}
		return nil, err
	}
	resp := toCardResponse(card, providerCard.BalanceMinor)
	return &resp, nil
}

type FreezeCardUsecase struct {
	provider cardout.CardProvider
	cards    cardout.CardRepository
}

func NewFreezeCardUsecase(provider cardout.CardProvider, cards cardout.CardRepository) *FreezeCardUsecase {
	return &FreezeCardUsecase{provider: provider, cards: cards}
}

func (u *FreezeCardUsecase) Execute(ctx context.Context, req cardin.GetCardRequest) (*cardin.CardResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}
	card, err := getOwnedCard(ctx, u.cards, req.UserID, req.CardID)
	if err != nil {
		return nil, err
	}
	if card.Status() == domain.StatusFailed || card.Status() == domain.StatusClosed {
		return nil, domain.ErrInvalidStatusTransition
	}

	if card.Status() != domain.StatusFrozen {
		key := fmt.Sprintf("freeze-%s-%s", card.ID(), cardStateKey(card))
		if err := u.provider.Freeze(ctx, card.ProviderCardID(), key); err != nil {
			return nil, err
		}
		if err := card.Freeze(); err != nil {
			return nil, err
		}
		if err := updateCardState(ctx, u.cards, card); err != nil {
			return nil, err
		}
	}

	providerCard, err := refreshCard(ctx, u.provider, u.cards, card)
	if err != nil {
		return nil, err
	}
	resp := toCardResponse(card, providerCard.BalanceMinor)
	return &resp, nil
}

type UnfreezeCardUsecase struct {
	provider cardout.CardProvider
	cards    cardout.CardRepository
}

func NewUnfreezeCardUsecase(provider cardout.CardProvider, cards cardout.CardRepository) *UnfreezeCardUsecase {
	return &UnfreezeCardUsecase{provider: provider, cards: cards}
}

func (u *UnfreezeCardUsecase) Execute(ctx context.Context, req cardin.GetCardRequest) (*cardin.CardResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}
	card, err := getOwnedCard(ctx, u.cards, req.UserID, req.CardID)
	if err != nil {
		return nil, err
	}
	if card.Status() == domain.StatusActive {
		providerCard, err := refreshCard(ctx, u.provider, u.cards, card)
		if err != nil {
			return nil, err
		}
		resp := toCardResponse(card, providerCard.BalanceMinor)
		return &resp, nil
	}
	if card.Status() != domain.StatusFrozen {
		return nil, ErrCardNotFrozen
	}

	key := fmt.Sprintf("unfreeze-%s-%s", card.ID(), cardStateKey(card))
	if err := u.provider.Unfreeze(ctx, card.ProviderCardID(), key); err != nil {
		return nil, err
	}
	if err := card.Unfreeze(); err != nil {
		return nil, err
	}
	if err := updateCardState(ctx, u.cards, card); err != nil {
		return nil, err
	}

	providerCard, err := refreshCard(ctx, u.provider, u.cards, card)
	if err != nil {
		return nil, err
	}
	resp := toCardResponse(card, providerCard.BalanceMinor)
	return &resp, nil
}

type RevealCardUsecase struct {
	provider cardout.CardProvider
	cards    cardout.CardRepository
}

func NewRevealCardUsecase(provider cardout.CardProvider, cards cardout.CardRepository) *RevealCardUsecase {
	return &RevealCardUsecase{provider: provider, cards: cards}
}

func (u *RevealCardUsecase) Execute(ctx context.Context, req cardin.RevealCardRequest) (*cardin.RevealResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}
	card, err := getOwnedCard(ctx, u.cards, req.UserID, req.CardID)
	if err != nil {
		return nil, err
	}
	if card.Status() == domain.StatusFailed || card.Status() == domain.StatusClosed || card.Status() == domain.StatusPending {
		return nil, cardout.ErrProviderCardNotReady
	}
	revealed, err := u.provider.Reveal(ctx, card.ProviderCardID())
	if err != nil {
		return nil, err
	}
	return &cardin.RevealResponse{
		Number:         revealed.Number,
		CVV:            revealed.CVV,
		Expiry:         revealed.Expiry,
		BillingAddress: revealed.BillingAddress,
		DetailsURL:     revealed.DetailsURL,
	}, nil
}

type ListCodesUsecase struct {
	provider cardout.CardProvider
	cards    cardout.CardRepository
}

func NewListCodesUsecase(provider cardout.CardProvider, cards cardout.CardRepository) *ListCodesUsecase {
	return &ListCodesUsecase{provider: provider, cards: cards}
}

func (u *ListCodesUsecase) Execute(ctx context.Context, req cardin.ListCodesRequest) (*cardin.CodesResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}
	card, err := getOwnedCard(ctx, u.cards, req.UserID, req.CardID)
	if err != nil {
		return nil, err
	}
	if card.Status() == domain.StatusFailed || card.Status() == domain.StatusClosed || card.Status() == domain.StatusPending {
		return nil, cardout.ErrProviderCardNotReady
	}
	result, err := u.provider.ListCodes(ctx, card.ProviderCardID())
	if err != nil {
		return nil, err
	}
	codes := make([]cardin.CodeResponse, 0, len(result.Codes))
	for _, code := range result.Codes {
		codes = append(codes, cardin.CodeResponse{
			Code:       code.Code,
			Kind:       code.Kind,
			ReceivedAt: code.ReceivedAt,
		})
	}
	return &cardin.CodesResponse{
		Codes:            codes,
		WalletCodeStatus: result.WalletCodeStatus,
	}, nil
}

type ListTransactionsUsecase struct {
	provider cardout.CardProvider
	cards    cardout.CardRepository
}

func NewListTransactionsUsecase(provider cardout.CardProvider, cards cardout.CardRepository) *ListTransactionsUsecase {
	return &ListTransactionsUsecase{provider: provider, cards: cards}
}

func (u *ListTransactionsUsecase) Execute(ctx context.Context, req cardin.ListTransactionsRequest) ([]cardin.TransactionResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}
	card, err := getOwnedCard(ctx, u.cards, req.UserID, req.CardID)
	if err != nil {
		return nil, err
	}
	transactions, err := u.provider.ListTransactions(ctx, card.ProviderCardID())
	if err != nil {
		return nil, err
	}
	items := make([]cardin.TransactionResponse, 0, len(transactions))
	for _, tx := range transactions {
		items = append(items, cardin.TransactionResponse{
			ID:            tx.ID,
			Description:   tx.Description,
			AmountMinor:   tx.AmountMinor,
			Status:        tx.Status,
			DeclineReason: tx.DeclineReason,
			Date:          tx.Date,
		})
	}
	return items, nil
}
