CREATE TABLE case_evidence (
 case_id TEXT PRIMARY KEY REFERENCES moderation_cases(id) ON DELETE CASCADE,
 body TEXT NOT NULL CHECK(char_length(body)<=5000),
 post_updated_at TIMESTAMPTZ NOT NULL,
 captured_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 expires_at TIMESTAMPTZ NOT NULL DEFAULT (clock_timestamp()+interval '90 days')
);
CREATE INDEX case_evidence_expiry_idx ON case_evidence(expires_at);
ALTER TABLE moderation_audit DROP CONSTRAINT moderation_audit_action_check;
ALTER TABLE moderation_audit ADD CONSTRAINT moderation_audit_action_check CHECK(action IN ('report','claim','release','dismiss','warn','appeal','accept_appeal','reject_appeal','hide_post','restore_post','requeue','suspend_account','release_account','read_evidence'));
CREATE TABLE notification_outbox (
 event_id TEXT PRIMARY KEY CHECK(event_id ~ '^[0-9a-f]{64}$'),
 kind TEXT NOT NULL CHECK(kind IN ('moderation_warning','moderation_report_resolved','moderation_appeal_accepted','moderation_appeal_rejected')),
 recipient_id TEXT NOT NULL CHECK(recipient_id ~ '^[0-9a-f]{32}$'),
 actor_id TEXT NOT NULL CHECK(actor_id='00000000000000000000000000000000'),
 resource_id TEXT NOT NULL CHECK(resource_id ~ '^[0-9a-f]{32}$'),
 next_attempt TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX moderation_notification_due_idx ON notification_outbox(next_attempt,event_id);
