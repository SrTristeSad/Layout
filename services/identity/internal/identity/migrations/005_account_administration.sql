ALTER TABLE accounts ADD COLUMN suspended BOOLEAN NOT NULL DEFAULT false;
CREATE TABLE account_status_audit (
 seq BIGSERIAL PRIMARY KEY,
 actor_id TEXT NOT NULL,
 target_id TEXT NOT NULL,
 suspended BOOLEAN NOT NULL,
 reason TEXT NOT NULL CHECK(char_length(reason) BETWEEN 1 AND 500),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX account_status_audit_target_idx ON account_status_audit(target_id,seq DESC);
INSERT INTO permissions(name) VALUES ('identity.accounts.manage');
INSERT INTO role_permissions(role_name,permission_name) VALUES ('admin','identity.accounts.manage');
