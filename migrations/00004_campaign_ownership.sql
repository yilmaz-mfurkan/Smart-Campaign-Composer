-- +goose Up

-- A campaign may only refer to its own snapshot, analysis and generated content.
-- The earlier foreign keys only checked that the record exists, so a bug could
-- have approved the audience of another campaign.
--
-- A foreign key needs a unique constraint on the columns it refers to. The IDs
-- are already unique, so these two add no new restriction.
ALTER TABLE audience_snapshots ADD UNIQUE (id, campaign_id);
ALTER TABLE llm_generations ADD UNIQUE (id, campaign_id);

-- While the reference is null, the constraint is not checked.
ALTER TABLE campaigns
    DROP CONSTRAINT campaigns_current_snapshot_id_fkey,
    DROP CONSTRAINT campaigns_current_analysis_id_fkey,
    ADD CONSTRAINT campaigns_own_snapshot
        FOREIGN KEY (current_snapshot_id, id) REFERENCES audience_snapshots (id, campaign_id),
    ADD CONSTRAINT campaigns_own_analysis
        FOREIGN KEY (current_analysis_id, id) REFERENCES llm_generations (id, campaign_id);

ALTER TABLE campaign_contents
    DROP CONSTRAINT campaign_contents_current_generation_id_fkey,
    ADD CONSTRAINT campaign_contents_own_generation
        FOREIGN KEY (current_generation_id, campaign_id) REFERENCES llm_generations (id, campaign_id);
