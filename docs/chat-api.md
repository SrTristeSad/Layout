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
http://127.0.0.1:8087. No Docker. This initial version uses REST polling.
WebSocket, presence, typing, group chats, notifications, attachments,
message deletion, spam controls beyond local throttling, account deletion
coordination, database encryption and end-to-end encryption are pending.
Messages are stored as ordinary text in the database; protect backups and
restrict database access. TLS for remote transport is required.
