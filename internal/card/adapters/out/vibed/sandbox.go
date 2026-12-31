package vibed

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
)

type sandboxTransactionBody struct {
	AmountUSD json.Number `json:"amount_usd"`
	Merchant  string      `json:"merchant"`
	Outcome   string      `json:"outcome"`
}

type rawSandboxTransaction struct {
	Transaction struct {
		ID            string  `json:"id"`
		Status        string  `json:"status"`
		DeclineReason *string `json:"decline_reason"`
	} `json:"transaction"`
}

func (c *Client) PayPayment(ctx context.Context, providerPaymentID, idempotencyKey string) error {
	path := "/sandbox/payments/" + url.PathEscape(providerPaymentID) + "/pay"
	return c.do(ctx, http.MethodPost, path, nil, idempotencyKey, nil)
}

func (c *Client) CreateTransaction(ctx context.Context, req cardout.SandboxTransactionRequest) (*cardout.SandboxTransactionResult, error) {
	body := sandboxTransactionBody{
		AmountUSD: json.Number(shareddomain.FormatDecimalUSD(req.AmountMinor)),
		Merchant:  req.Merchant,
		Outcome:   req.Outcome,
	}
	path := "/sandbox/cards/" + url.PathEscape(req.ProviderCardID) + "/transactions"

	var raw rawSandboxTransaction
	if err := c.do(ctx, http.MethodPost, path, body, req.IdempotencyKey, &raw); err != nil {
		return nil, err
	}
	return &cardout.SandboxTransactionResult{
		ID:            raw.Transaction.ID,
		Status:        raw.Transaction.Status,
		DeclineReason: raw.Transaction.DeclineReason,
	}, nil
}

func (c *Client) ActivateCard(ctx context.Context, providerCardID, idempotencyKey string) error {
	path := "/sandbox/cards/" + url.PathEscape(providerCardID) + "/activate"
	return c.do(ctx, http.MethodPost, path, nil, idempotencyKey, nil)
}
