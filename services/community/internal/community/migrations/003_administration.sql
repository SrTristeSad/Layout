ALTER TABLE communities ADD COLUMN avatar_id TEXT NOT NULL DEFAULT '' CHECK(avatar_id='' OR avatar_id ~ '^[0-9a-f]{32}$');
ALTER TABLE communities ADD COLUMN cover_id TEXT NOT NULL DEFAULT '' CHECK(cover_id='' OR cover_id ~ '^[0-9a-f]{32}$');
ALTER TABLE communities ADD COLUMN archived BOOLEAN NOT NULL DEFAULT false;
CREATE TABLE community_audit (
 seq BIGSERIAL PRIMARY KEY,
 community_id TEXT NOT NULL REFERENCES communities(id) ON DELETE CASCADE,
 actor_id TEXT NOT NULL CHECK(actor_id ~ '^[0-9a-f]{32}$'),
 target_id TEXT NOT NULL DEFAULT '' CHECK(target_id='' OR target_id ~ '^[0-9a-f]{32}$'),
 action TEXT NOT NULL,
 previous_role TEXT NOT NULL DEFAULT '',
 next_role TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX community_audit_idx ON community_audit(community_id,seq DESC);
