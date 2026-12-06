CREATE TABLE communities (
 id TEXT COLLATE "C" PRIMARY KEY CHECK(id ~ '^[0-9a-f]{32}$'),
 owner_id TEXT NOT NULL CHECK(owner_id ~ '^[0-9a-f]{32}$'),
 kind TEXT NOT NULL CHECK(kind IN ('group','page')),
 name TEXT NOT NULL CHECK(char_length(name) BETWEEN 1 AND 100),
 description TEXT NOT NULL DEFAULT '' CHECK(char_length(description)<=2000),
 visibility TEXT NOT NULL CHECK(visibility IN ('public','private')),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE community_members (
 community_id TEXT NOT NULL REFERENCES communities(id) ON DELETE CASCADE,
 account_id TEXT COLLATE "C" NOT NULL CHECK(account_id ~ '^[0-9a-f]{32}$'),
 role TEXT NOT NULL CHECK(role IN ('owner','admin','moderator','member','pending')),
 joined_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(community_id,account_id)
);
CREATE UNIQUE INDEX community_one_owner ON community_members(community_id) WHERE role='owner';
CREATE INDEX community_members_account_idx ON community_members(account_id,community_id);
CREATE INDEX community_public_idx ON communities(id) WHERE visibility='public';
