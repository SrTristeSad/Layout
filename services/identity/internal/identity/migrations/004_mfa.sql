ALTER TABLE accounts ADD COLUMN mfa_secret BYTEA;
ALTER TABLE accounts ADD COLUMN mfa_last_step BIGINT NOT NULL DEFAULT -1;
ALTER TABLE accounts ADD COLUMN mfa_pending BYTEA;
ALTER TABLE accounts ADD COLUMN mfa_pending_until TIMESTAMPTZ;
ALTER TABLE accounts ADD COLUMN mfa_pending_version BIGINT;
CREATE TABLE mfa_recovery_codes (
 account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
 code_hash BYTEA NOT NULL CHECK (octet_length(code_hash)=32),
 PRIMARY KEY(account_id, code_hash)
);
