package cardout

import "context"

// WebhookEventRepository records provider webhook events for idempotency. Raw
// webhook bodies are never stored.
type WebhookEventRepository interface {
	// Claim records the event if it is new. It returns processed=true when the
	// same event was already fully handled, so the caller can skip it.
	Claim(ctx context.Context, provider, providerEventID string) (processed bool, err error)
	// MarkProcessed marks an event as done after its work succeeded.
	MarkProcessed(ctx context.Context, provider, providerEventID string) error
}
