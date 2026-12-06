ALTER TABLE posts ADD COLUMN community_id TEXT COLLATE "C" NOT NULL DEFAULT '' CHECK(community_id='' OR community_id ~ '^[0-9a-f]{32}$');
ALTER TABLE posts ADD CONSTRAINT community_posts_private CHECK(community_id='' OR visibility='private');
CREATE INDEX posts_community_created_idx ON posts(community_id,created_at DESC,id DESC) WHERE community_id<>'';
