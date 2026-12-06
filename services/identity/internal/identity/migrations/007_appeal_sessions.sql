CREATE TABLE appeal_sessions (
 token_hash BYTEA PRIMARY KEY CHECK(octet_length(token_hash)=32),
 account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
 credential_version BIGINT NOT NULL,
 expires_at TIMESTAMPTZ NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX appeal_sessions_account_idx ON appeal_sessions(account_id);
CREATE INDEX appeal_sessions_expiry_idx ON appeal_sessions(expires_at);
