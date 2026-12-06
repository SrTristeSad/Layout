# Chat API v1

Chat owns a separate PostgreSQL database. All conversation and message operations
require a live Identity session. Only the two participants may read or modify
conversation state. A caller cannot supply a sender ID.

Prefix: /api/v1/chat

| Method | Path | Input / result |
|---|---|---|
| GET | /status | database readiness |
| POST | /conversations | {"peer_id":"ACCOUNT_ID"}; create or retrieve, 200 |
| GET | /conversations | own conversations, limit and after cursor |
| GET | /conversations/{id} | own conversation metadata |
| POST | /conversations/{id}/messages | {"client_id":"CLIENT_ID","body":"Hello"} |
| GET | /conversations/{id}/messages | history, limit and before sequence |
| PUT | /conversations/{id}/read | {"seq":42}; monotonic read receipt |

One conversation per unordered pair. Self conversations are forbidden. IDs
are 32 lowercase hexadecimal characters. Generate a random client_id for
each new message and reuse it only for retries of the same body. A retry
returns the original message (200); reusing the ID with different content
returns 409. Messages contain conversation_id, seq, sender_id, client_id,
body and created_at. A transaction locks the conversation and allocates a
strictly increasing sequence; duplicate requests do not allocate another.
Text is 1–4000 characters, nonblank; clients must render it as plain text.

Conversation lists are ordered by opaque ID; after is the previous cursor.
Message history is newest first by seq; before is the previous cursor
(exclusive). Both use limit 1–50, default 20, and return items and
next_cursor (empty at end). Conversation metadata includes last_seq,
read_seq and peer_read_seq. A read update cannot decrease the watermark
or exceed the last message sequence. No automatic read on fetch.
These are read confirmations, not network delivery confirmations.

A new conversation or message requires an existing target account and no
block in either direction. This release permits messages to any known
nonblocked account, not just friends. Blocking prevents new messages,
conversation creation and new read receipts; the participants retain access
to their preexisting history and read markers. Cross-service block checks
are not atomic with the chat transaction: a concurrent block may race with
an already authorized operation. Identity/Social outages deny new actions.
404 conceals nonmembership, 409 blocked or idempotency conflict, 400 invalid
input, 429 local rate limit, 503 dependency/storage failure. Chat permits
120 requests/min/account and 30 combined sends/creates/min/account;
32 concurrent protected requests and 4-second overall context deadline.
Gateway limits 180 requests/min/peer. No public deployment.

## Native setup

    CREATE ROLE layout_chat LOGIN;
    \password layout_chat
    CREATE DATABASE layout_chat OWNER layout_chat;

Set CHAT_DATABASE_URL to the dedicated DSN. Generate independent random
32-byte hexadecimal keys. Add chat to IDENTITY_SERVICE_KEYS and
SOCIAL_SERVICE_KEYS, retaining previous entries. Set CHAT_IDENTITY_KEY and
CHAT_SOCIAL_KEY to the respective matching values. Chat has permission to
query account existence and bilateral relationship access. Internal routes
remain private. IDENTITY_URL and SOCIAL_URL default to ports 8081 and 8083.

    go run ./services/chat/cmd/chat

CHAT_ADDR defaults to 127.0.0.1:8087 and Gateway CHAT_URL to
http://127.0.0.1:8087. No Docker. REST writes and WebSocket synchronization are supported (see below).
Group chats, attachments,
message deletion, spam controls beyond local throttling, account deletion
coordination, database encryption and end-to-end encryption are pending.
Messages are stored as ordinary text in the database; protect backups and
restrict database access. TLS for remote transport is required.

## Realtime conversation stream

GET /api/v1/chat/conversations/{id}/sync?after=0&limit=50 returns an
ascending page from the database with conversation, items, next_seq and
has_more. Use the last durably processed sequence as after; 0 means from
the beginning. Participants can recover old history even after a block.

WebSocket: ws://127.0.0.1:8080/api/v1/chat/conversations/{id}/stream.
For remote deployments use WSS. No query parameters or token in the URL.
Within five seconds of upgrade, send exactly one text JSON frame:

    {"authorization":"Bearer TOKEN","after":0}

The server validates the token, participant membership and bilateral blocks.
It sends {"type":"sync","page":{...}} with the same schema as REST sync.
The first frame also provides the current read watermarks even if there are
no new messages. Subsequent frames contain new messages or receipt updates.
If has_more is true, additional pages are sent on subsequent polls. Send
messages and read acknowledgments through the existing REST endpoints.
After authentication, only typing commands are accepted (see below). WebSocket ping/pong is used
for liveness. Clients must handle server ping, reconnect with exponential
backoff and jitter, and persist the last processed sequence. Duplicate
events across reconnections are possible; deduplicate by conversation and seq.

The server reads committed messages at least every three seconds while healthy, including messages written by another Chat instance. Local successful message and receipt writes wake the relevant conversation streams, coalesced to a minimum two-second interval between polls. This is bounded local signaling with database polling fallback, not a distributed event bus. Each poll revalidates the session, membership
and block status. Revocation or blocking closes the stream on the next
check, subject to normal distributed race/latency. A policy violation uses
close 1008; capacity or temporary Social failure may use 1013. Streams end
after 30 minutes and must reconnect. Maximum 24 sockets per process,
3 per authenticated account per process, 10 authenticated attempts per
minute/account. Gateway's ordinary peer rate limit also applies to upgrades.
No compression; authentication frame limited to 4096 bytes. Native clients
may omit Origin; browser clients need explicit allowed origins in the
comma-separated CHAT_WS_ORIGINS setting (exact origins, no trailing slash,
e.g. http://127.0.0.1:3000). No cookies or URL tokens accepted. Do not expose
the development listener publicly. The process exit closes hijacked sockets;
graceful draining and distributed connection quotas remain pending. Reconnect is implemented in the protocol, not an automatic client.

## Conversation presence and typing

Each sync frame includes presence: {"peer_online":true,"peer_typing":false}.
Online means the other participant has an authorized WebSocket open for this
same conversation on this Chat process; it does not mean the account is online
globally. With multiple connections, any peer connection counts as online.
To send transient typing state, send {"type":"typing","active":true} after the
initial sync. Refresh every three seconds while typing, and send active:false
when finished. Commands must be spaced by at least 200 ms; faster or invalid
commands close the stream with 1008. The server coalesces typing commands and
applies the latest after rechecking session, membership and blocks. Typing
expires after six seconds without refresh, or when the relevant connection
closes. Multiple peer connections are aggregated; other conversations and
the sender's own connections are excluded. Presence changes may generate an
otherwise empty sync page. Clients should persist only message sequence,
not transient state.

The in-process hub wakes streams after local committed sends/read receipts,
joins/leaves and typing changes. No durable content or tokens enter the hub.
Wakeups are hints only; database snapshots remain authoritative. Ephemeral
state is neither persisted nor shared between instances. A disconnected or
revoked peer disappears when its stream closes or fails revalidation. No
global last-seen endpoint, presence history, distributed event transport,
durable outbox or notification service is implemented yet. Users cannot
currently opt out of conversation presence; global presence is not exposed.

Optional durable message notifications are available through the Notification Service; see [Notification API](notifications-api.md). Configure CHAT_NOTIFICATIONS_KEY to enable the transactional outbox.
