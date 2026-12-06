CREATE TABLE platform_settings (
 singleton BOOLEAN PRIMARY KEY DEFAULT true CHECK(singleton),
 name TEXT NOT NULL CHECK(char_length(name) BETWEEN 1 AND 80),
 registration_enabled BOOLEAN NOT NULL,
 maintenance BOOLEAN NOT NULL,
 chat_enabled BOOLEAN NOT NULL,
 community_enabled BOOLEAN NOT NULL,
 revision BIGINT NOT NULL CHECK(revision>0)
);
INSERT INTO platform_settings VALUES(true,'Layout',true,false,true,true,1);
CREATE TABLE settings_audit (
 seq BIGSERIAL PRIMARY KEY,
 actor_id TEXT NOT NULL CHECK(actor_id ~ '^[0-9a-f]{32}$'),
 previous JSONB NOT NULL,
 current JSONB NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
