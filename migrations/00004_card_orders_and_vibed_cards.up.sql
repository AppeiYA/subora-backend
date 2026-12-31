-- Cards are no longer owned by a single subscription. A user has one guard
-- card shared by trials; a dedicated card can be attached to a subscription
-- through the nullable subscriptions.card_id.
ALTER TABLE virtual_cards DROP CONSTRAINT IF EXISTS virtual_cards_status_check;
ALTER TABLE virtual_cards DROP COLUMN IF EXISTS subscription_id;
ALTER TABLE virtual_cards ADD COLUMN IF NOT EXISTS last4 VARCHAR(4) NULL;
ALTER TABLE virtual_cards ALTER COLUMN status SET DEFAULT 'pending';
ALTER TABLE virtual_cards
    ADD CONSTRAINT virtual_cards_status_check
    CHECK (status IN ('pending', 'active', 'frozen', 'failed', 'closed'));

ALTER TABLE subscriptions
    ADD COLUMN IF NOT EXISTS card_id VARCHAR(36) NULL REFERENCES virtual_cards(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_subscriptions_card_id ON subscriptions(card_id);

-- One row per customer payment that buys a card or a top-up. The idempotency
-- key is saved before the provider call and reused on retries.
CREATE TABLE IF NOT EXISTS card_orders (
    id VARCHAR(36) PRIMARY KEY,
    user_id VARCHAR(36) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider_payment_id VARCHAR(128) NULL UNIQUE,
    purpose VARCHAR(20) NOT NULL CHECK (purpose IN ('card', 'topup')),
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    status VARCHAR(20) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'waiting', 'paid', 'processing', 'completed', 'failed', 'expired', 'underpaid')),
    idempotency_key VARCHAR(128) NOT NULL UNIQUE,
    card_id VARCHAR(36) NULL REFERENCES virtual_cards(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_card_orders_user_id ON card_orders(user_id);
CREATE INDEX IF NOT EXISTS idx_card_orders_card_id ON card_orders(card_id);
