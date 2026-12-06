ALTER TABLE profiles ADD COLUMN avatar_id TEXT NOT NULL DEFAULT '' CHECK (avatar_id='' OR avatar_id ~ '^[0-9a-f]{32}$');
ALTER TABLE profiles ADD COLUMN cover_id TEXT NOT NULL DEFAULT '' CHECK (cover_id='' OR cover_id ~ '^[0-9a-f]{32}$');
