ALTER TABLE post_enforcement RENAME TO case_enforcement;
ALTER TABLE case_enforcement ADD COLUMN expires_at TIMESTAMPTZ;
ALTER TABLE moderation_audit DROP CONSTRAINT moderation_audit_action_check;
ALTER TABLE moderation_audit ADD CONSTRAINT moderation_audit_action_check CHECK(action IN ('report','claim','release','dismiss','warn','appeal','accept_appeal','reject_appeal','hide_post','restore_post','requeue','suspend_account','release_account'));
