-- +goose Up

-- Due retries are claimed before new messages. A message has a retry deadline
-- from its first claim on, so each of the two queries has its own small index.
DROP INDEX messages_next;
CREATE INDEX messages_next_retry ON messages (channel, next_attempt_at, id)
    WHERE status = 'pending' AND retry_deadline IS NOT NULL;
CREATE INDEX messages_next_new ON messages (channel, next_attempt_at, id)
    WHERE status = 'pending' AND retry_deadline IS NULL;

-- An attempt with an unknown result may have been accepted. No later event
-- proves the opposite, so the message can only end as sent or unknown.
ALTER TABLE messages ADD CONSTRAINT messages_ambiguous_is_not_unsent
    CHECK (NOT (has_ambiguous_attempt AND status IN ('failed', 'skipped')));

-- A connection that could not be opened is neither ambiguous nor a failure of
-- the message, but it is worth seeing in the history.
ALTER TABLE message_attempts
    DROP CONSTRAINT message_attempts_outcome_check,
    ADD CONSTRAINT message_attempts_outcome_check CHECK (outcome IN (
        'accepted', 'rejected', 'rate_limited', 'temporary_error', 'ambiguous',
        'key_conflict', 'not_sent', 'connection_failed', 'lease_expired'));

-- The circuit breaker of a channel. There is no separate state column that could
-- contradict these:
--   closed     too few consecutive failures
--   open       enough failures, circuit_open_until is in the future
--   half open  enough failures, circuit_open_until has passed
ALTER TABLE channel_limits
    ADD COLUMN consecutive_failures integer NOT NULL DEFAULT 0,
    ADD COLUMN circuit_open_until   timestamptz,
    -- Increases when the circuit opens and when a test request starts. A result
    -- changes the circuit only if its permit has the current number.
    ADD COLUMN circuit_no           integer NOT NULL DEFAULT 0;
