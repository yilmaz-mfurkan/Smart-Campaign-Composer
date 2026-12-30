-- +goose Up

-- The share of a large audience must describe the same moment as the audience.
-- The number of customers today would drift away from the snapshot.
--
-- No default: snapshots are not created by any released version, so there are no
-- rows whose number we would have to invent.
ALTER TABLE audience_snapshots
    ADD COLUMN customer_count integer NOT NULL,
    ADD CONSTRAINT audience_snapshots_counts CHECK (
        matched_count BETWEEN 0 AND customer_count
        AND sms_count BETWEEN 0 AND matched_count
        AND email_count BETWEEN 0 AND matched_count);
