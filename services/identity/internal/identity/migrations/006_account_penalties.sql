CREATE TABLE account_penalties (
 case_id TEXT PRIMARY KEY CHECK(case_id ~ '^[0-9a-f]{32}$'),
 account_id TEXT NOT NULL REFERENCES accounts(id),
 version BIGINT NOT NULL CHECK(version>0),
 active BOOLEAN NOT NULL,
 expires_at TIMESTAMPTZ,
 actor_id TEXT NOT NULL CHECK(actor_id ~ '^[0-9a-f]{32}$'),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX account_penalties_active_idx ON account_penalties(account_id,expires_at) WHERE active;
CREATE FUNCTION identity_penalized(subject TEXT) RETURNS BOOLEAN
 LANGUAGE SQL STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM account_penalties WHERE account_id=subject AND active AND (expires_at IS NULL OR expires_at>statement_timestamp()))
 $$;
