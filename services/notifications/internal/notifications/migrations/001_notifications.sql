CREATE TABLE notification_preferences (
 account_id TEXT NOT NULL CHECK(account_id ~ '^[0-9a-f]{32}$'),
 kind TEXT NOT NULL CHECK(kind IN ('message','comment','reaction','follow','friend_request','friend_accept')),
 enabled BOOLEAN NOT NULL,
 PRIMARY KEY(account_id,kind)
);
CREATE TABLE notifications (
 seq BIGSERIAL PRIMARY KEY,
 source TEXT NOT NULL CHECK(source IN ('chat','posts','social')),
 event_id TEXT NOT NULL CHECK(event_id ~ '^[0-9a-f]{64}$'),
 kind TEXT NOT NULL CHECK(kind IN ('message','comment','reaction','follow','friend_request','friend_accept')),
 recipient_id TEXT NOT NULL CHECK(recipient_id ~ '^[0-9a-f]{32}$'),
 actor_id TEXT NOT NULL CHECK(actor_id ~ '^[0-9a-f]{32}$'),
 resource_id TEXT NOT NULL CHECK(resource_id ~ '^[0-9a-f]{32}$'),
 suppressed BOOLEAN NOT NULL DEFAULT false,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 read_at TIMESTAMPTZ,
 UNIQUE(source,event_id), CHECK(recipient_id<>actor_id)
);
CREATE INDEX notifications_recipient_idx ON notifications(recipient_id,seq DESC) WHERE NOT suppressed;
CREATE INDEX notifications_unread_idx ON notifications(recipient_id,seq) WHERE NOT suppressed AND read_at IS NULL;
