package vibed

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
)

type rawCard struct {
	ID                string      `json:"id"`
	Status            string      `json:"status"`
	Frozen            bool        `json:"frozen"`
	Last4             string      `json:"last4"`
	BalanceUSD        json.Number `json:"balance_usd"`
	Currency          string      `json:"currency"`
	ActivationPending bool        `json:"activation_pending"`
	ClientRef         string      `json:"client_ref"`
}

type rawRevealedCard struct {
	rawCard
	Number         string `json:"number"`
	CVV            string `json:"cvv"`
	Expiry         string `json:"expiry"`
	BillingAddress string `json:"billing_address"`
	DetailsURL     string `json:"details_url"`
}

func (c *Client) GetCard(ctx context.Context, providerCardID string) (*cardout.ProviderCard, error) {
	if strings.TrimSpace(providerCardID) == "" {
		return nil, cardout.ErrProviderUnavailable
	}
	var raw rawCard
	if err := c.do(ctx, http.MethodGet, "/cards/"+url.PathEscape(providerCardID), nil, "", &raw); err != nil {
		return nil, err
	}
	// GET /cards/{id} answers a flat card object with its own id. Anything else
	// (empty body, {}, a wrapped POST /cards envelope, another card's payload)
	// must not be allowed to overwrite local card state.
	if raw.ID == "" || raw.ID != providerCardID {
		return nil, cardout.ErrProviderInvalidResponse
	}
	status, ok := normalizeCardStatus(raw.Status, raw.Frozen, raw.ActivationPending)
	if !ok {
		return nil, cardout.ErrProviderInvalidResponse
	}
	if raw.Last4 != "" && !domain.IsValidLast4(raw.Last4) {
		return nil, cardout.ErrProviderInvalidResponse
	}
	balanceMinor, err := parseOptionalMoney(raw.BalanceUSD)
	if err != nil {
		return nil, cardout.ErrProviderInvalidResponse
	}
	currency := raw.Currency
	if currency == "" {
		currency = shareddomain.CurrencyUSD
	}
	return &cardout.ProviderCard{
		ProviderCardID: raw.ID,
		Status:         status,
		Frozen:         raw.Frozen,
		Last4:          raw.Last4,
		BalanceMinor:   balanceMinor,
		Currency:       currency,
	}, nil
}

func (c *Client) Reveal(ctx context.Context, providerCardID string) (*cardout.RevealedCard, error) {
	var raw rawRevealedCard
	if err := c.do(ctx, http.MethodGet, "/cards/"+url.PathEscape(providerCardID)+"?reveal=true", nil, "", &raw); err != nil {
		return nil, err
	}
	return &cardout.RevealedCard{
		Number:         raw.Number,
		CVV:            raw.CVV,
		Expiry:         raw.Expiry,
		BillingAddress: raw.BillingAddress,
		DetailsURL:     raw.DetailsURL,
	}, nil
}

func (c *Client) Freeze(ctx context.Context, providerCardID, idempotencyKey string) error {
	return c.do(ctx, http.MethodPost, "/cards/"+url.PathEscape(providerCardID)+"/freeze", nil, idempotencyKey, nil)
}

func (c *Client) Unfreeze(ctx context.Context, providerCardID, idempotencyKey string) error {
	return c.do(ctx, http.MethodPost, "/cards/"+url.PathEscape(providerCardID)+"/unfreeze", nil, idempotencyKey, nil)
}

func normalizeCardStatus(status string, frozen, activationPending bool) (string, bool) {
	if activationPending {
		return "pending", true
	}
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "active":
		if frozen {
			return "frozen", true
		}
		return "active", true
	case "frozen":
		return "frozen", true
	case "pending", "processing", "issuing":
		return "pending", true
	case "failed", "cancelled", "canceled":
		return "failed", true
	case "closed":
		return "closed", true
	default:
		return "", false
	}
}
