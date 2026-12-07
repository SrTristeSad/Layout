ALTER TABLE credit_ledger DROP CONSTRAINT credit_ledger_kind_check;
ALTER TABLE credit_ledger ADD CONSTRAINT credit_ledger_kind_check CHECK(kind IN ('grant','revoke','transfer','purchase'));
-- The combined constraint in migration 001 was unnamed. Replace it by
-- matching its definition, rather than relying on generated names.
DO $$
DECLARE n text;
BEGIN
 SELECT conname INTO STRICT n FROM pg_constraint
 WHERE conrelid='credit_ledger'::regclass AND contype='c'
 AND pg_get_constraintdef(oid) LIKE '%kind%grant%debit_id%';
 EXECUTE format('ALTER TABLE credit_ledger DROP CONSTRAINT %I',n);
END $$;
ALTER TABLE credit_ledger ADD CONSTRAINT credit_ledger_operation_check CHECK(
 (kind='grant' AND debit_id='00000000000000000000000000000000' AND char_length(reason)>0)
 OR (kind='revoke' AND credit_id='00000000000000000000000000000000' AND char_length(reason)>0)
 OR (kind='transfer' AND debit_id=actor_id AND credit_id<>'00000000000000000000000000000000' AND reason='')
 OR (kind='purchase' AND debit_id=actor_id AND credit_id<>'00000000000000000000000000000000' AND reason ~ '^[0-9a-f]{32}$')
);
CREATE TABLE digital_products (
 id TEXT COLLATE "C" PRIMARY KEY CHECK(id ~ '^[0-9a-f]{32}$'),
 creator_id TEXT NOT NULL CHECK(creator_id ~ '^[0-9a-f]{32}$' AND creator_id<>'00000000000000000000000000000000'),
 kind TEXT NOT NULL CHECK(kind IN ('content','subscription')),
 title TEXT NOT NULL CHECK(char_length(title) BETWEEN 1 AND 100),
 description TEXT NOT NULL CHECK(char_length(description)<=500),
 content TEXT NOT NULL CHECK(char_length(content) BETWEEN 1 AND 5000),
 price BIGINT NOT NULL CHECK(price BETWEEN 1 AND 1000000),
 duration_days INTEGER NOT NULL CHECK(duration_days BETWEEN 0 AND 365),
 active BOOLEAN NOT NULL DEFAULT true,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 CHECK((kind='content' AND duration_days=0) OR (kind='subscription' AND duration_days BETWEEN 1 AND 365))
);
CREATE INDEX digital_products_creator_idx ON digital_products(creator_id,id);
CREATE INDEX digital_products_active_idx ON digital_products(id) WHERE active;
CREATE TABLE product_purchases (
 ledger_seq BIGINT PRIMARY KEY REFERENCES credit_ledger(seq),
 buyer_id TEXT COLLATE "C" NOT NULL CHECK(buyer_id ~ '^[0-9a-f]{32}$'),
 request_id TEXT NOT NULL CHECK(request_id ~ '^[0-9a-f]{32}$'),
 product_id TEXT COLLATE "C" NOT NULL REFERENCES digital_products(id),
 price BIGINT NOT NULL CHECK(price BETWEEN 1 AND 1000000),
 expires_at TIMESTAMPTZ,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(buyer_id,request_id)
);
CREATE INDEX product_purchases_buyer_idx ON product_purchases(buyer_id,ledger_seq DESC);
CREATE TABLE product_entitlements (
 buyer_id TEXT COLLATE "C" NOT NULL CHECK(buyer_id ~ '^[0-9a-f]{32}$'),
 product_id TEXT COLLATE "C" NOT NULL REFERENCES digital_products(id),
 expires_at TIMESTAMPTZ,
 PRIMARY KEY(buyer_id,product_id)
);
