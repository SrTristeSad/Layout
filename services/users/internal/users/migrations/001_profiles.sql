CREATE TABLE profiles (
 account_id TEXT PRIMARY KEY CHECK (account_id ~ '^[0-9a-f]{32}$'),
 username TEXT NOT NULL UNIQUE CHECK (username ~ '^[a-z0-9_]{3,30}$'),
 display_name TEXT NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 80),
 bio TEXT NOT NULL DEFAULT '' CHECK (char_length(bio)<=500),
 visibility TEXT NOT NULL DEFAULT 'private' CHECK (visibility IN ('public','private')),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX profiles_public_username_idx ON profiles(username text_pattern_ops) WHERE visibility='public';
