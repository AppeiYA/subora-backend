package vibed

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
)

type createPaymentBody struct {
	Type      string      `json:"type"`
	CardID    string      `json:"card_id,omitempty"`
	AmountUSD json.Number `json:"amount_usd"`
	ClientRef string      `json:"client_ref,omitempty"`
	CardType  string      `json:"card_type,omitempty"`
	Email     string      `json:"email,omitempty"`
	Name      string      `json:"name,omitempty"`
}

type rawPayment struct {
	ID          string      `json:"id"`
	Status      string      `json:"status"`
	Purpose     string      `json:"purpose"`
	CardID      string      `json:"card_id"`
	ClientRef   string      `json:"client_ref"`
	AmountUSD   json.Number `json:"amount_usd"`
	PriceUSD    json.Number `json:"price_usd"`
	FeeUSD      json.Number `json:"fee_usd"`
	PayAmount   json.Number `json:"pay_amount"`
	PayCurrency string      `json:"pay_currency"`
	PayNetwork  string      `json:"pay_network"`
	PayAddress  string      `json:"pay_address"`
	CheckoutURL string      `json:"checkout_url"`
	ExpiresAt   string      `json:"expires_at"`
}

func (c *Client) CreatePayment(ctx context.Context, req cardout.CreatePaymentRequest) (*cardout.ProviderPayment, error) {
	body := createPaymentBody{
		Type:      req.Type,
		AmountUSD: json.Number(shareddomain.FormatDecimalUSD(req.AmountMinor)),
		ClientRef: req.ClientRef,
		Email:     req.Email,
		Name:      req.Name,
	}
	if req.Type == "card" {
		// Subora uses online cards only: cheaper, no phone and no switch-on wait.
		body.CardType = "online"
	}
	if req.Type == "topup" {
		body.CardID = req.ProviderCardID
	}

	var raw rawPayment
	if err := c.do(ctx, http.MethodPost, "/payments", body, req.IdempotencyKey, &raw); err != nil {
		return nil, err
	}
	return convertPayment(raw)
}

func (c *Client) GetPayment(ctx context.Context, providerPaymentID string) (*cardout.ProviderPayment, error) {
	if strings.TrimSpace(providerPaymentID) == "" {
		return nil, cardout.ErrProviderUnavailable
	}
	var raw rawPayment
	path := "/payments/" + url.PathEscape(providerPaymentID)
	if err := c.do(ctx, http.MethodGet, path, nil, "", &raw); err != nil {
		return nil, err
	}
	return convertPayment(raw)
}

func convertPayment(raw rawPayment) (*cardout.ProviderPayment, error) {
	amountMinor, err := parseOptionalMoney(raw.AmountUSD)
	if err != nil {
		return nil, cardout.ErrProviderUnavailable
	}
	priceMinor, err := parseOptionalMoney(raw.PriceUSD)
	if err != nil {
		return nil, cardout.ErrProviderUnavailable
	}
	payAmountMinor, err := parseOptionalMoney(raw.PayAmount)
	if err != nil {
		return nil, cardout.ErrProviderUnavailable
	}

	return &cardout.ProviderPayment{
		ProviderPaymentID: raw.ID,
		Status:            normalizePaymentStatus(raw.Status),
		Purpose:           strings.ToLower(strings.TrimSpace(raw.Purpose)),
		ProviderCardID:    raw.CardID,
		ClientRef:         raw.ClientRef,
		AmountMinor:       amountMinor,
		PriceMinor:        priceMinor,
		PayAmountMinor:    payAmountMinor,
		PayCurrency:       raw.PayCurrency,
		PayNetwork:        raw.PayNetwork,
		PayAddress:        raw.PayAddress,
		CheckoutURL:       raw.CheckoutURL,
		ExpiresAt:         raw.ExpiresAt,
	}, nil
}

func normalizePaymentStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "waiting":
		return "waiting"
	case "paid":
		return "paid"
	case "processing":
		return "processing"
	case "completed":
		return "completed"
	case "failed":
		return "failed"
	case "expired":
		return "expired"
	case "underpaid":
		return "underpaid"
	case "canceled", "cancelled":
		return "failed"
	case "":
		return "waiting"
	default:
		return "pending"
	}
}

func parseOptionalMoney(value json.Number) (int64, error) {
	s := strings.TrimSpace(value.String())
	if s == "" {
		return 0, nil
	}
	minor, err := shareddomain.ParseDecimalUSD(s)
	if err != nil {
		if errors.Is(err, shareddomain.ErrInvalidDecimalUSD) {
			return 0, err
		}
		return 0, err
	}
	return minor, nil
}
