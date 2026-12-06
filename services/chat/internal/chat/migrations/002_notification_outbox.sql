CREATE TABLE notification_outbox (
 event_id TEXT PRIMARY KEY CHECK(event_id ~ '^[0-9a-f]{64}$'),
 recipient_id TEXT NOT NULL CHECK(recipient_id ~ '^[0-9a-f]{32}$'),
 actor_id TEXT NOT NULL CHECK(actor_id ~ '^[0-9a-f]{32}$'),
 resource_id TEXT NOT NULL CHECK(resource_id ~ '^[0-9a-f]{32}$'),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 next_attempt TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX notification_outbox_due_idx ON notification_outbox(next_attempt,event_id);
