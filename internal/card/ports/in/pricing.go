package cardin

import "context"

type OnlinePricingResponse struct {
	CardIssueMinor     int64  `json:"card_issue_minor"`
	TopupFeePercent    string `json:"topup_fee_percent"`
	TopupFixedFeeMinor int64  `json:"topup_fixed_fee_minor"`
	TopupMinMinor      int64  `json:"topup_min_minor"`
}

type PricingResponse struct {
	OnlineCard OnlinePricingResponse `json:"online_card"`
}

type GetPricingUsecaseInt interface {
	Execute(ctx context.Context) (*PricingResponse, error)
}
