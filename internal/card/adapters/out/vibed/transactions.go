package vibed

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
)

type rawTransaction struct {
	ID            string      `json:"id"`
	Description   string      `json:"description"`
	AmountUSD     json.Number `json:"amount_usd"`
	Status        string      `json:"status"`
	DeclineReason *string     `json:"decline_reason"`
	Date          string      `json:"date"`
}

type rawTransactions struct {
	Data []rawTransaction `json:"data"`
}

func (c *Client) ListTransactions(ctx context.Context, providerCardID string) ([]cardout.Transaction, error) {
	var raw rawTransactions
	if err := c.do(ctx, http.MethodGet, "/cards/"+url.PathEscape(providerCardID)+"/transactions", nil, "", &raw); err != nil {
		return nil, err
	}

	transactions := make([]cardout.Transaction, 0, len(raw.Data))
	for _, item := range raw.Data {
		amountMinor, err := parseOptionalMoney(item.AmountUSD)
		if err != nil {
			return nil, cardout.ErrProviderUnavailable
		}
		transactions = append(transactions, cardout.Transaction{
			ID:            item.ID,
			Description:   item.Description,
			AmountMinor:   amountMinor,
			Status:        item.Status,
			DeclineReason: item.DeclineReason,
			Date:          item.Date,
		})
	}
	return transactions, nil
}

type rawCode struct {
	Code       string `json:"code"`
	Kind       string `json:"kind"`
	ReceivedAt string `json:"received_at"`
}

type rawCodes struct {
	Codes            []rawCode `json:"codes"`
	WalletCodeStatus string    `json:"wallet_code_status"`
}

func (c *Client) ListCodes(ctx context.Context, providerCardID string) (*cardout.CodesResult, error) {
	var raw rawCodes
	if err := c.do(ctx, http.MethodGet, "/cards/"+url.PathEscape(providerCardID)+"/codes", nil, "", &raw); err != nil {
		return nil, err
	}
	codes := make([]cardout.VerificationCode, 0, len(raw.Codes))
	for _, item := range raw.Codes {
		codes = append(codes, cardout.VerificationCode{
			Code:       item.Code,
			Kind:       item.Kind,
			ReceivedAt: item.ReceivedAt,
		})
	}
	return &cardout.CodesResult{
		Codes:            codes,
		WalletCodeStatus: raw.WalletCodeStatus,
	}, nil
}
