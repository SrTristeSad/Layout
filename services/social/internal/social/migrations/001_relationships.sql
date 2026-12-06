CREATE TABLE relationship_pairs (
 low_id TEXT COLLATE "C" NOT NULL CHECK (low_id ~ '^[0-9a-f]{32}$'),
 high_id TEXT COLLATE "C" NOT NULL CHECK (high_id ~ '^[0-9a-f]{32}$'),
 low_follows BOOLEAN NOT NULL DEFAULT false,
 high_follows BOOLEAN NOT NULL DEFAULT false,
 low_blocks BOOLEAN NOT NULL DEFAULT false,
 high_blocks BOOLEAN NOT NULL DEFAULT false,
 requester TEXT,
 friends BOOLEAN NOT NULL DEFAULT false,
 PRIMARY KEY(low_id,high_id),
 CHECK(low_id<high_id),
 CHECK(requester IS NULL OR requester IN (low_id,high_id)),
 CHECK(NOT friends OR requester IS NULL),
 CHECK(NOT (low_blocks OR high_blocks) OR (NOT low_follows AND NOT high_follows AND NOT friends AND requester IS NULL))
);
CREATE INDEX relationship_pairs_high_idx ON relationship_pairs(high_id,low_id);
