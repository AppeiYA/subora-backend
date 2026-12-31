DROP INDEX IF EXISTS idx_card_orders_card_id;
DROP INDEX IF EXISTS idx_card_orders_user_id;
DROP TABLE IF EXISTS card_orders;

DROP INDEX IF EXISTS idx_subscriptions_card_id;
ALTER TABLE subscriptions DROP COLUMN IF EXISTS card_id;

ALTER TABLE virtual_cards DROP CONSTRAINT IF EXISTS virtual_cards_status_check;
ALTER TABLE virtual_cards ALTER COLUMN status SET DEFAULT 'frozen';
ALTER TABLE virtual_cards
    ADD CONSTRAINT virtual_cards_status_check
    CHECK (status IN ('active', 'frozen', 'closed'));
ALTER TABLE virtual_cards DROP COLUMN IF EXISTS last4;
ALTER TABLE virtual_cards
    ADD COLUMN IF NOT EXISTS subscription_id VARCHAR(36) NULL REFERENCES subscriptions(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_virtual_cards_subscription_id ON virtual_cards(subscription_id);
