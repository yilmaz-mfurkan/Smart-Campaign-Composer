-- The provider owns its database and creates this on every start.

CREATE TABLE IF NOT EXISTS accepted_messages (
    -- One row is one acceptance. The primary key is what makes a second
    -- acceptance under the same key impossible. Rows are never deleted.
    idempotency_key     text PRIMARY KEY,
    provider_message_id uuid NOT NULL DEFAULT gen_random_uuid(),
    campaign_id         text NOT NULL,
    channel             text NOT NULL,
    recipient           text NOT NULL,
    subject             text NOT NULL, -- empty for SMS
    body                text NOT NULL,
    accepted_at         timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS accepted_messages_recipient
    ON accepted_messages (campaign_id, channel, recipient);
