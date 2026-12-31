package cardin

import "context"

type RevealCardRequest struct {
	UserID string
	CardID string
}

// RevealResponse carries sensitive card details. Never log it.
type RevealResponse struct {
	Number         string `json:"number,omitempty"`
	CVV            string `json:"cvv,omitempty"`
	Expiry         string `json:"expiry,omitempty"`
	BillingAddress string `json:"billing_address,omitempty"`
	DetailsURL     string `json:"details_url,omitempty"`
}

type RevealCardUsecaseInt interface {
	Execute(ctx context.Context, req RevealCardRequest) (*RevealResponse, error)
}
