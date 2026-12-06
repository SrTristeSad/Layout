ALTER TABLE posts ADD COLUMN platform_hidden BOOLEAN NOT NULL DEFAULT false;
CREATE TABLE platform_post_holds (
 case_id TEXT PRIMARY KEY CHECK(case_id ~ '^[0-9a-f]{32}$'),
 post_id TEXT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
 version BIGINT NOT NULL CHECK(version>0),
 active BOOLEAN NOT NULL,
 actor_id TEXT NOT NULL CHECK(actor_id ~ '^[0-9a-f]{32}$'),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX platform_post_holds_active_idx ON platform_post_holds(post_id) WHERE active;
