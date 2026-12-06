CREATE TABLE conversations (
 id TEXT COLLATE "C" PRIMARY KEY CHECK(id ~ '^[0-9a-f]{32}$'),
 low_id TEXT COLLATE "C" NOT NULL CHECK(low_id ~ '^[0-9a-f]{32}$'),
 high_id TEXT COLLATE "C" NOT NULL CHECK(high_id ~ '^[0-9a-f]{32}$'),
 last_seq BIGINT NOT NULL DEFAULT 0 CHECK(last_seq>=0),
 low_read BIGINT NOT NULL DEFAULT 0 CHECK(low_read>=0 AND low_read<=last_seq),
 high_read BIGINT NOT NULL DEFAULT 0 CHECK(high_read>=0 AND high_read<=last_seq),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(low_id,high_id), CHECK(low_id<high_id)
);
CREATE INDEX conversations_low_idx ON conversations(low_id,updated_at DESC,id DESC);
CREATE INDEX conversations_high_idx ON conversations(high_id,updated_at DESC,id DESC);
CREATE TABLE messages (
 conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
 seq BIGINT NOT NULL CHECK(seq>0),
 sender_id TEXT NOT NULL CHECK(sender_id ~ '^[0-9a-f]{32}$'),
 client_id TEXT NOT NULL CHECK(client_id ~ '^[0-9a-f]{32}$'),
 body TEXT NOT NULL CHECK(char_length(body) BETWEEN 1 AND 4000),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(conversation_id,seq),
 UNIQUE(conversation_id,sender_id,client_id)
);
