ALTER TABLE posts ADD COLUMN media_ids TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE posts ADD CONSTRAINT posts_media_limit CHECK (cardinality(media_ids)<=10);
