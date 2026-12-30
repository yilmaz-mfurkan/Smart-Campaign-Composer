-- +goose Up

-- Content is stale when the rule or the intent has other values than the ones it
-- was written for (based_on_rule, based_on_intent). A version number would also
-- change when the marketer restores the old values.
--
-- campaigns.version still protects against concurrent edits, and rule_version
-- still connects a snapshot to its rule.
ALTER TABLE campaigns DROP COLUMN intent_version;
ALTER TABLE campaign_contents
    DROP COLUMN based_on_rule_version,
    DROP COLUMN based_on_intent_version;
