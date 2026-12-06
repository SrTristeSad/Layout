ALTER TABLE community_members DROP CONSTRAINT community_members_role_check;
ALTER TABLE community_members ADD CONSTRAINT community_members_role_check CHECK(role IN ('owner','admin','moderator','member','pending','banned'));
