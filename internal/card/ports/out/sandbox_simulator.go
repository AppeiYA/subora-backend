package cardout

import "context"

// SandboxTransactionRequest imitates a purchase on a sandbox card.
type SandboxTransactionRequest struct {
	IdempotencyKey string
	ProviderCardID string
	AmountMinor    int64
	Merchant       string
	Outcome        string // "approved" or "declined"
}

// SandboxTransactionResult is what the sandbox reports for a transaction. A
// frozen card can be reported as declined with a decline reason.
type SandboxTransactionResult struct {
	ID            string
	Status        string
	DeclineReason *string
}

// SandboxSimulator is the separate port for Vibed's /sandbox routes. It is
// wired to HTTP routes only when APP_ENV is not production.
type SandboxSimulator interface {
	PayPayment(ctx context.Context, providerPaymentID, idempotencyKey string) error
	CreateTransaction(ctx context.Context, req SandboxTransactionRequest) (*SandboxTransactionResult, error)
	ActivateCard(ctx context.Context, providerCardID, idempotencyKey string) error
}
