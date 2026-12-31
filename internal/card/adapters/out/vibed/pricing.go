package vibed

import (
	"context"
	"encoding/json"
	"net/http"

	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
)

type rawPricing struct {
	OnlineCard *struct {
		CardIssueUSD     json.Number `json:"card_issue_usd"`
		TopupFeePercent  json.Number `json:"topup_fee_percent"`
		TopupFixedFeeUSD json.Number `json:"topup_fixed_fee_usd"`
		TopupMinUSD      json.Number `json:"topup_min_usd"`
	} `json:"online_card"`
}

func (c *Client) Pricing(ctx context.Context) (*cardout.Pricing, error) {
	var raw rawPricing
	if err := c.do(ctx, http.MethodGet, "/pricing", nil, "", &raw); err != nil {
		return nil, err
	}
	if raw.OnlineCard == nil {
		return nil, cardout.ErrProviderUnavailable
	}
	issue, err := sharedMoney(raw.OnlineCard.CardIssueUSD)
	if err != nil {
		return nil, err
	}
	fixedFee, err := parseOptionalMoney(raw.OnlineCard.TopupFixedFeeUSD)
	if err != nil {
		return nil, cardout.ErrProviderUnavailable
	}
	minAmount, err := parseOptionalMoney(raw.OnlineCard.TopupMinUSD)
	if err != nil {
		return nil, cardout.ErrProviderUnavailable
	}
	return &cardout.Pricing{
		OnlineCard: cardout.OnlinePricing{
			CardIssueMinor:     issue,
			TopupFeePercent:    raw.OnlineCard.TopupFeePercent.String(),
			TopupFixedFeeMinor: fixedFee,
			TopupMinMinor:      minAmount,
		},
	}, nil
}

func sharedMoney(value json.Number) (int64, error) {
	minor, err := parseOptionalMoney(value)
	if err != nil {
		return 0, cardout.ErrProviderUnavailable
	}
	return minor, nil
}
