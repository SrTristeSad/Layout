# Notification API v1

Independent PostgreSQL database, authenticated recipient-only notification
inbox, read state and preferences. Initial producer integration is Chat.
The internal protocol also accepts scoped Posts and Social events, but
those producers are not yet wired.

Prefix: /api/v1/notifications

| Method | Path | Operation |
|---|---|---|
| GET | /status | Database readiness |
| GET | /items?limit=20&before=CURSOR&unread=true | Own inbox |
| GET | /unread-count | Own unread count |
| PUT | /items/{seq}/read | Mark one own item read |
| PUT | /read-all | {"through":42}, mark own items through sequence |
| GET | /preferences | Own preferences |
| PUT | /preferences/{kind} | {"enabled":false} |

Items contain seq, kind, actor_id, resource_id, created_at and read. No
message body or email is copied. Sort by sequence descending, use the last
next_cursor as before (exclusive); empty means end. Limit 1–50, default 20.
Read-all uses a caller-supplied upper bound. Read operations are idempotent.
Sequences are global database identifiers, not per-account contiguous counters.
Preference kinds: message, comment, reaction, follow, friend_request,
friend_accept. Default enabled. Preference changes affect events ingested
after the change, not existing items; suppressed events remain deduplication
receipts. A replay cannot resurrect a suppressed event. Preferences do not
disable actual messages.

Internal POST /internal/v1/events requires scoped service credentials.
Chat may submit message, Posts comment/reaction, Social follow/friend_request/
friend_accept. A valid event contains event_id (64 lowercase hex), kind,
recipient_id, actor_id, resource_id (32 lowercase hex, no self recipient).
Event keys are unique per producer; same event replay returns 204,
conflicting payload returns 409. Public clients cannot publish events.
Notification records are historical signals, not authorization for
resources; the underlying service must authorize opening a resource.
Events reflect authorization at producer time. Blocking after that check
does not remove historical notifications or suppress already queued events.
Block filtering at delivery/read time, aggregation, expiry/retention,
push/email notifications and multi-device realtime delivery are pending.
No automatic notification retention yet; monitor database growth.

## Native setup

    CREATE ROLE layout_notifications LOGIN;
    \password layout_notifications
    CREATE DATABASE layout_notifications OWNER layout_notifications;

Set NOTIFICATIONS_DATABASE_URL to the dedicated DSN. Add a new notifications
key in IDENTITY_SERVICE_KEYS and set NOTIFICATIONS_IDENTITY_KEY to its matching
value. Generate a different random 32-byte hex key for Chat, put it under
chat in NOTIFICATIONS_SERVICE_KEYS, and set CHAT_NOTIFICATIONS_KEY in Chat.
Restart Identity and Chat. Run:

    go run ./services/notifications/cmd/notifications

NOTIFICATIONS_ADDR defaults to 127.0.0.1:8088; NOTIFICATIONS_URL defaults to
http://127.0.0.1:8088 for Gateway and Chat. No Docker.

Chat writes an outbox event in the same transaction as a new message when
CHAT_NOTIFICATIONS_KEY is configured. A worker claims up to ten due entries
every two seconds when idle, leases them for 60 seconds, publishes and
deletes on acknowledged success. Failures retry after lease expiration;
duplicates are safe at the receiver. No message bodies in the outbox.
An offline recipient can see delivered notifications later. Worker outages
or restarts leave persisted pending events. Permanent failures require
operator intervention; no dead-letter queue or bounded retention yet.
If the key is absent, new messages do not produce outbox events; there is
no backfill. The worker is HTTP based, not NATS. Do not expose this stack
publicly.
