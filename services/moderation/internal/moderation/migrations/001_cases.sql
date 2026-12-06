CREATE TABLE moderation_cases (
 id TEXT COLLATE "C" PRIMARY KEY CHECK(id ~ '^[0-9a-f]{32}$'),
 reporter_id TEXT NOT NULL CHECK(reporter_id ~ '^[0-9a-f]{32}$'),
 target_type TEXT NOT NULL CHECK(target_type IN ('account','post')),
 target_id TEXT NOT NULL CHECK(target_id ~ '^[0-9a-f]{32}$'),
 subject_id TEXT NOT NULL CHECK(subject_id ~ '^[0-9a-f]{32}$'),
 category TEXT NOT NULL CHECK(category IN ('spam','harassment','fraud','violence','sexual_content','privacy','other')),
 description TEXT NOT NULL CHECK(char_length(description)<=2000),
 status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','assigned','dismissed','warned')),
 assignee_id TEXT NOT NULL DEFAULT '' CHECK(assignee_id='' OR assignee_id ~ '^[0-9a-f]{32}$'),
 decision_note TEXT NOT NULL DEFAULT '' CHECK(char_length(decision_note)<=2000),
 appeal_status TEXT NOT NULL DEFAULT 'none' CHECK(appeal_status IN ('none','pending','accepted','rejected')),
 appeal_text TEXT NOT NULL DEFAULT '' CHECK(char_length(appeal_text)<=2000),
 appeal_reviewer TEXT NOT NULL DEFAULT '' CHECK(appeal_reviewer='' OR appeal_reviewer ~ '^[0-9a-f]{32}$'),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 CHECK(reporter_id<>subject_id),
 CHECK((status='open')=(assignee_id='')),
 CHECK(appeal_status='none' OR status='warned')
);
CREATE UNIQUE INDEX moderation_open_report_idx ON moderation_cases(reporter_id,target_type,target_id) WHERE status IN ('open','assigned');
CREATE INDEX moderation_reporter_idx ON moderation_cases(reporter_id,id);
CREATE INDEX moderation_subject_idx ON moderation_cases(subject_id,id) WHERE status='warned';
CREATE INDEX moderation_queue_idx ON moderation_cases(status,id);
CREATE INDEX moderation_appeals_idx ON moderation_cases(id) WHERE appeal_status='pending';
CREATE TABLE moderation_audit (
 seq BIGSERIAL PRIMARY KEY,
 case_id TEXT NOT NULL REFERENCES moderation_cases(id),
 actor_id TEXT NOT NULL CHECK(actor_id ~ '^[0-9a-f]{32}$'),
 action TEXT NOT NULL CHECK(action IN ('report','claim','release','dismiss','warn','appeal','accept_appeal','reject_appeal')),
 note TEXT NOT NULL DEFAULT '' CHECK(char_length(note)<=2000),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX moderation_audit_case_idx ON moderation_audit(case_id,seq DESC);
