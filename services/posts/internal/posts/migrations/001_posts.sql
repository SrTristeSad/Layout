CREATE TABLE posts (
 id TEXT COLLATE "C" PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'),
 author_id TEXT NOT NULL CHECK (author_id ~ '^[0-9a-f]{32}$'),
 body TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 5000),
 visibility TEXT NOT NULL CHECK (visibility IN ('public','friends','private')),
 revision BIGINT NOT NULL DEFAULT 1,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX posts_author_idx ON posts(author_id,id);
CREATE TABLE comments (
 id TEXT COLLATE "C" PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'),
 post_id TEXT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
 author_id TEXT NOT NULL CHECK (author_id ~ '^[0-9a-f]{32}$'),
 body TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 1000),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX comments_post_idx ON comments(post_id,id);
CREATE TABLE reactions (
 post_id TEXT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
 account_id TEXT NOT NULL CHECK (account_id ~ '^[0-9a-f]{32}$'),
 kind TEXT NOT NULL CHECK (kind IN ('like','love','haha','wow','sad','angry')),
 PRIMARY KEY(post_id,account_id)
);
