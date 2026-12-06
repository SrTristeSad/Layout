ALTER TABLE accounts ADD COLUMN email_verified_at TIMESTAMPTZ;
ALTER TABLE accounts ADD COLUMN credential_version BIGINT NOT NULL DEFAULT 1;
CREATE TABLE account_actions (
    token_hash BYTEA PRIMARY KEY CHECK (octet_length(token_hash)=32),
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    purpose TEXT NOT NULL CHECK (purpose IN ('verify','reset')),
    expires_at TIMESTAMPTZ NOT NULL,
    UNIQUE (account_id,purpose)
);
CREATE INDEX account_actions_expiry_idx ON account_actions(expires_at);
