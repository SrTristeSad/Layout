ALTER TABLE posts ADD COLUMN hidden BOOLEAN NOT NULL DEFAULT false CHECK(NOT hidden OR community_id<>'');
CREATE TABLE community_post_audit (
 seq BIGSERIAL PRIMARY KEY,
 community_id TEXT NOT NULL CHECK(community_id ~ '^[0-9a-f]{32}$'),
 post_id TEXT NOT NULL CHECK(post_id ~ '^[0-9a-f]{32}$'),
 actor_id TEXT NOT NULL CHECK(actor_id ~ '^[0-9a-f]{32}$'),
 hidden BOOLEAN NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX community_post_audit_idx ON community_post_audit(community_id,seq DESC);
