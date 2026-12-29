-- +goose Up

CREATE TABLE messages (
    -- Also the idempotency key at the provider. It never changes.
    id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id           uuid NOT NULL REFERENCES campaigns (id),
    customer_id           bigint NOT NULL REFERENCES customers (id),
    channel               text NOT NULL CHECK (channel IN ('sms', 'email')),
    recipient             text NOT NULL,
    subject               text,
    body                  text NOT NULL,
    status                text NOT NULL DEFAULT 'pending' CHECK (status IN (
                              'pending', 'sending', 'sent', 'failed', 'skipped', 'unknown')),
    reason                text,
    claim_no              integer NOT NULL DEFAULT 0,
    failure_count         integer NOT NULL DEFAULT 0,
    has_ambiguous_attempt boolean NOT NULL DEFAULT false,
    next_attempt_at       timestamptz NOT NULL DEFAULT now(),
    lease_until           timestamptz,
    retry_deadline        timestamptz,

    -- One message per customer and channel, and therefore one idempotency key.
    UNIQUE (campaign_id, customer_id, channel),
    -- Recovery finds interrupted messages by their lease.
    CHECK ((status = 'sending') = (lease_until IS NOT NULL)),
    CHECK ((channel = 'email') = (subject IS NOT NULL))
);

-- The queue. Partial, so finished messages do not slow down claiming.
CREATE INDEX messages_next ON messages (channel, next_attempt_at, id)
    WHERE status = 'pending';
CREATE INDEX messages_expired_lease ON messages (lease_until)
    WHERE status = 'sending';
CREATE INDEX messages_passed_deadline ON messages (retry_deadline)
    WHERE status = 'pending' AND retry_deadline IS NOT NULL;
CREATE INDEX messages_counts ON messages (campaign_id, channel, status);

CREATE TABLE message_attempts (
    message_id  uuid NOT NULL REFERENCES messages (id),
    claim_no    integer NOT NULL,
    started_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    -- Null means the result is not known yet.
    outcome     text CHECK (outcome IN (
                    'accepted', 'rejected', 'rate_limited', 'temporary_error',
                    'ambiguous', 'key_conflict', 'not_sent', 'lease_expired')),
    http_status integer,
    error       text,
    PRIMARY KEY (message_id, claim_no)
);

-- State of the rate limiter. Created here and not by the seed, because sending
-- would silently stop without these rows.
CREATE TABLE channel_limits (
    channel        text PRIMARY KEY CHECK (channel IN ('sms', 'email')),
    next_slot      timestamptz NOT NULL DEFAULT now(),
    cooldown_until timestamptz
);

INSERT INTO channel_limits (channel) VALUES ('sms'), ('email');
