package cardpostgres

import (
	"context"
	"time"

	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
)

type WebhookEventRepository struct {
	repository db.Repository
}

func NewWebhookEventRepository(repository db.Repository) *WebhookEventRepository {
	return &WebhookEventRepository{repository: repository}
}

var _ cardout.WebhookEventRepository = (*WebhookEventRepository)(nil)

const claimWebhookEventQuery = `
	INSERT INTO webhook_events (id, provider, provider_event_id)
	VALUES (md5($1::text || ':' || $2::text), $1, $2)
	ON CONFLICT (provider_event_id) DO NOTHING
`

const getWebhookEventProcessedQuery = `
	SELECT processed_at
	FROM webhook_events
	WHERE provider = $1 AND provider_event_id = $2
`

// Claim records the event if it is new and reports whether it was already
// processed. The raw webhook body is never stored.
func (r *WebhookEventRepository) Claim(ctx context.Context, provider, providerEventID string) (bool, error) {
	exec := r.repository.Executor(ctx)
	if _, err := exec.ExecContext(ctx, claimWebhookEventQuery, provider, providerEventID); err != nil {
		return false, err
	}
	var processedAt *time.Time
	if err := exec.GetContext(ctx, &processedAt, getWebhookEventProcessedQuery, provider, providerEventID); err != nil {
		return false, err
	}
	return processedAt != nil, nil
}

const markWebhookEventProcessedQuery = `
	UPDATE webhook_events
	SET processed_at = CURRENT_TIMESTAMP
	WHERE provider = $1 AND provider_event_id = $2 AND processed_at IS NULL
`

func (r *WebhookEventRepository) MarkProcessed(ctx context.Context, provider, providerEventID string) error {
	_, err := r.repository.Executor(ctx).ExecContext(ctx, markWebhookEventProcessedQuery, provider, providerEventID)
	return err
}
