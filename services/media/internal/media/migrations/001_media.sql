CREATE TABLE media_files (
 id TEXT COLLATE "C" PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'),
 owner_id TEXT NOT NULL CHECK (owner_id ~ '^[0-9a-f]{32}$'),
 content_type TEXT NOT NULL CHECK (content_type IN ('image/jpeg','image/png')),
 size_bytes BIGINT NOT NULL CHECK (size_bytes BETWEEN 1 AND 25165824),
 width INTEGER NOT NULL CHECK (width BETWEEN 1 AND 4096),
 height INTEGER NOT NULL CHECK (height BETWEEN 1 AND 4096),
 sha256 TEXT NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 CHECK (width::bigint * height <= 12000000)
);
CREATE INDEX media_owner_idx ON media_files(owner_id,id);
