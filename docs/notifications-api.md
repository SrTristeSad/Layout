# Notification API v1

Independent PostgreSQL database, authenticated recipient-only notification
inbox, read state and preferences. Chat, Posts and Social produce events through independent transactional outboxes.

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
The receiver checks bilateral blocks at ingestion and permanently suppresses blocked events. Inbox and unread count also exclude actors currently blocked in either direction. After unblocking, previously visible historical notifications may reappear; events suppressed on ingestion never reappear. Aggregation, expiry/retention,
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

## Posts and Social integration

Add independent posts and social keys to NOTIFICATIONS_SERVICE_KEYS. Set
POSTS_NOTIFICATIONS_KEY and SOCIAL_NOTIFICATIONS_KEY in their respective
processes; missing keys disable new outbox writes (no backfill).
Add notifications to SOCIAL_SERVICE_KEYS and configure matching
NOTIFICATIONS_SOCIAL_KEY in Notifications; this key is now required.
Social exposes a private, Notifications-only bilateral blocked-peer lookup
(maximum 5000 peers; failure or overflow fails closed for inbox/count).
Ingestion checks blocks via the existing scoped access endpoint. On Social
failure producers retry. Authorization is a snapshot across services, not
a distributed transaction.

Posts emits comment events to the post owner and reaction events only when
a reaction is newly added; switching reaction type does not emit another.
Self-actions emit nothing. Removing and re-adding a reaction creates a new
event. Social emits follow, friend_request and friend_accept on actual
state transitions, not no-op retries. Social resource_id is the actor ID.
Post resource_id is the post ID. Deleted resources or reversed actions
do not retract historical events. All writes use the same local transaction
as the domain mutation. Posts/Social workers lease up to eight events for
90 seconds and retry with the original event ID. Existing Chat worker remains
unchanged. No distributed push stream or notification WebSocket yet; use
the unread-count and inbox endpoints to refresh clients.

## Moderation decision events

The dedicated moderation service key may publish moderation_warning,
moderation_report_resolved, moderation_appeal_accepted and
moderation_appeal_rejected. These are system events: actor_id is omitted
from the public inbox item; resource_id is the case ID. The internal wire
actor is the fixed all-zero system identifier, not an account. Social block
filtering does not suppress moderation system events; ordinary inbox access
still requires a normal session and successful blocked-peer lookup.
Recipient preferences apply to these four kinds. Case data stays in
Moderation, never in notification bodies. See [Evidence and decision
notifications](moderation-api.md#evidence-and-decision-notifications).
