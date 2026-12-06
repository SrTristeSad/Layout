# Social API v1

The Social Service owns the relationship graph in a separate PostgreSQL database.
Every relationship operation requires a live bearer session. Actor IDs are
derived from Identity, not input headers. Targets are 32-character lowercase
hex account IDs. Self relationships are rejected. New follows, friendship
requests and blocks require the target account to exist in Identity.

Prefix: /api/v1/social

| Method | Path | Operation |
|---|---|---|
| GET | /status | Database readiness |
| GET | /relationships/{id} | Current relationship relative to caller |
| POST | /relationships/{id}/follow | Follow |
| POST | /relationships/{id}/unfollow | Unfollow |
| POST | /relationships/{id}/friend-request | Request friendship |
| POST | /relationships/{id}/friend-accept | Accept incoming request |
| POST | /relationships/{id}/friend-decline | Decline incoming request |
| POST | /relationships/{id}/friend-remove | Remove friendship or cancel pending request |
| POST | /relationships/{id}/block | Block and remove both directions of follows and friendship |
| POST | /relationships/{id}/unblock | Remove own block without restoring relationships |
| GET | /connections/{kind} | List own connections |
| GET | /counts | Count own followers, following and friends |

POST operations have no body and return 204 on success. A pending request
cannot be accepted by its sender. A reverse request must be explicitly accepted.
Follow and friendship are independent. Blocking is directional but prevents
new follows and friendships in either direction. Both accounts may block one
another. Only the caller's block status is exposed; other users' block lists
are never exposed. Invalid transitions or blocked relationships return 409.
Missing targets on new operations return 404. Invalid sessions return 401,
unavailable dependencies 503, invalid IDs 400, and throttling 429.

Connection kinds: followers, following, friends, incoming, outgoing, blocks.
Lists return account IDs and next_cursor, sorted by account ID, with optional
limit (1–50, default 20) and after (previous cursor). Counts and lists are for
the current account only. State exposes following, followed_by, friendship
(none/outgoing/incoming/friends), and blocking (own block only).

Pair-level transaction locks serialize mutations across both directions.
A single normalized pair row and database constraints prevent contradictory
relationship state. Empty pair rows are removed. There are no foreign keys
to another service's database.

## Native setup

Create a dedicated PostgreSQL role and database:

    CREATE ROLE layout_social LOGIN;
    \password layout_social
    CREATE DATABASE layout_social OWNER layout_social;

Configure Identity with a separate random service key named social in
IDENTITY_SERVICE_KEYS, preserving any users key. Set SOCIAL_IDENTITY_KEY to
the matching key and SOCIAL_DATABASE_URL to the new database DSN.
SOCIAL_ADDR defaults to 127.0.0.1:8083, IDENTITY_URL to http://127.0.0.1:8081.
Gateway SOCIAL_URL defaults to http://127.0.0.1:8083.

    go run ./services/social/cmd/social

## Boundaries

The Social Service does not yet apply profile visibility to follows or friendship
requests; a known account ID can be followed even if its profile is private or
not created. Private profile fields remain protected by Users. Blocking currently
enforces only relationship operations; profile visibility, search, future posts,
messages and notifications must integrate Social block checks before production.
There are no follow approval requests, notifications, account deletion cleanup
or cross-service events yet. No anonymous relationship access. Gateway applies
120 requests/minute per peer; Social applies 60/minute per account. Both local.
