CREATE TABLE credit_wallets (
 account_id TEXT COLLATE "C" PRIMARY KEY CHECK(account_id ~ '^[0-9a-f]{32}$' AND account_id<>'00000000000000000000000000000000'),
 balance BIGINT NOT NULL DEFAULT 0 CHECK(balance BETWEEN 0 AND 1000000000)
);
CREATE TABLE credit_ledger (
 seq BIGSERIAL PRIMARY KEY,
 actor_id TEXT NOT NULL CHECK(actor_id ~ '^[0-9a-f]{32}$' AND actor_id<>'00000000000000000000000000000000'),
 request_id TEXT NOT NULL CHECK(request_id ~ '^[0-9a-f]{32}$'),
 kind TEXT NOT NULL CHECK(kind IN ('grant','revoke','transfer')),
 debit_id TEXT COLLATE "C" NOT NULL CHECK(debit_id ~ '^[0-9a-f]{32}$'),
 credit_id TEXT COLLATE "C" NOT NULL CHECK(credit_id ~ '^[0-9a-f]{32}$'),
 amount BIGINT NOT NULL CHECK(amount BETWEEN 1 AND 1000000),
 reason TEXT NOT NULL CHECK(char_length(reason)<=200),
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(actor_id,request_id),
 CHECK(debit_id<>credit_id),
 CHECK((kind='grant' AND debit_id='00000000000000000000000000000000' AND char_length(reason)>0)
 OR (kind='revoke' AND credit_id='00000000000000000000000000000000' AND char_length(reason)>0)
 OR (kind='transfer' AND debit_id=actor_id AND credit_id<>'00000000000000000000000000000000' AND reason=''))
);
CREATE INDEX credit_ledger_debit_idx ON credit_ledger(debit_id,seq DESC);
CREATE INDEX credit_ledger_credit_idx ON credit_ledger(credit_id,seq DESC);
CREATE FUNCTION credit_ledger_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 RAISE EXCEPTION 'credit ledger is append-only';
END;
$$;
CREATE TRIGGER credit_ledger_no_mutation BEFORE UPDATE OR DELETE ON credit_ledger
 FOR EACH ROW EXECUTE FUNCTION credit_ledger_immutable();
