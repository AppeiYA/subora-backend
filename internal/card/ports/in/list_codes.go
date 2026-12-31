package cardin

import "context"

type ListCodesRequest struct {
	UserID string
	CardID string
}

// CodeResponse is a one-time verification code. Never log it.
type CodeResponse struct {
	Code       string `json:"code"`
	Kind       string `json:"kind"`
	ReceivedAt string `json:"received_at"`
}

type CodesResponse struct {
	Codes            []CodeResponse `json:"codes"`
	WalletCodeStatus string         `json:"wallet_code_status,omitempty"`
}

type ListCodesUsecaseInt interface {
	Execute(ctx context.Context, req ListCodesRequest) (*CodesResponse, error)
}
