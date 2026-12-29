-- +goose Up

CREATE TABLE campaigns (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    brief               text NOT NULL,
    status              text NOT NULL CHECK (status IN (
                            'analyzing', 'needs_input', 'analysis_failed',
                            'review', 'sending', 'completed')),
    version             integer NOT NULL DEFAULT 1,

    -- Null until the analysis succeeds or the marketer enters a rule.
    audience_scope      text CHECK (audience_scope IN ('SEGMENT', 'ALL_CUSTOMERS')),
    rule                jsonb,
    rule_version        integer NOT NULL DEFAULT 0,
    intent              jsonb,
    intent_version      integer NOT NULL DEFAULT 0,
    channels            text[] NOT NULL DEFAULT '{}'
                            CHECK (channels <@ ARRAY['sms', 'email']),
    dialog              jsonb NOT NULL DEFAULT '{}',

    -- A result is stored only if its analysis is still the current one.
    current_analysis_id uuid,
    current_snapshot_id bigint,

    approved_payload    jsonb,
    created_at          timestamptz NOT NULL DEFAULT now(),
    approved_at         timestamptz,
    completed_at        timestamptz
);

CREATE TABLE llm_generations (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id   uuid NOT NULL REFERENCES campaigns (id),
    kind          text NOT NULL CHECK (kind IN ('analysis', 'sms', 'email')),
    provider      text NOT NULL,
    model         text NOT NULL,
    status        text NOT NULL,
    started_at    timestamptz NOT NULL DEFAULT now(),
    input_tokens  integer,
    output_tokens integer,
    first_text_ms integer,
    total_ms      integer,
    error         jsonb
);

CREATE INDEX llm_generations_campaign ON llm_generations (campaign_id);

CREATE TABLE campaign_contents (
    campaign_id             uuid NOT NULL REFERENCES campaigns (id),
    channel                 text NOT NULL CHECK (channel IN ('sms', 'email')),
    status                  text NOT NULL DEFAULT 'empty' CHECK (status IN (
                                'empty', 'generating', 'ready', 'incomplete', 'failed')),
    subject                 text,
    body                    text,
    current_generation_id   uuid REFERENCES llm_generations (id),
    based_on_rule           jsonb,
    based_on_rule_version   integer,
    based_on_intent         jsonb,
    based_on_intent_version integer,
    last_error              jsonb,
    PRIMARY KEY (campaign_id, channel)
);

CREATE TABLE audience_snapshots (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    campaign_id    uuid NOT NULL REFERENCES campaigns (id),
    rule_version   integer NOT NULL,
    reference_time timestamptz NOT NULL,
    matched_count  integer NOT NULL,
    sms_count      integer NOT NULL,
    email_count    integer NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX audience_snapshots_campaign ON audience_snapshots (campaign_id);

CREATE TABLE snapshot_members (
    snapshot_id   bigint NOT NULL REFERENCES audience_snapshots (id),
    customer_id   bigint NOT NULL REFERENCES customers (id),
    first_name    text NOT NULL,
    last_name     text NOT NULL,
    city          text NOT NULL,
    sms_consent   boolean NOT NULL,
    email_consent boolean NOT NULL,
    PRIMARY KEY (snapshot_id, customer_id)
);

-- Added last because these tables refer to each other.
ALTER TABLE campaigns
    ADD FOREIGN KEY (current_analysis_id) REFERENCES llm_generations (id),
    ADD FOREIGN KEY (current_snapshot_id) REFERENCES audience_snapshots (id);
