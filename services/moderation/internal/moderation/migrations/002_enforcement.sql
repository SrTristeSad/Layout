ALTER TABLE moderation_audit DROP CONSTRAINT moderation_audit_action_check;
ALTER TABLE moderation_audit ADD CONSTRAINT moderation_audit_action_check CHECK(action IN ('report','claim','release','dismiss','warn','appeal','accept_appeal','reject_appeal','hide_post','restore_post','requeue'));
CREATE TABLE post_enforcement (
 case_id TEXT PRIMARY KEY REFERENCES moderation_cases(id),
 version BIGINT NOT NULL CHECK(version>0),
 active BOOLEAN NOT NULL,
 actor_id TEXT NOT NULL CHECK(actor_id ~ '^[0-9a-f]{32}$'),
 applied_version BIGINT NOT NULL DEFAULT 0 CHECK(applied_version>=0 AND applied_version<=version),
 outcome TEXT NOT NULL DEFAULT 'pending' CHECK(outcome IN ('pending','applied','target_missing','conflict')),
 next_attempt TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX post_enforcement_due_idx ON post_enforcement(next_attempt,case_id) WHERE outcome='pending';
