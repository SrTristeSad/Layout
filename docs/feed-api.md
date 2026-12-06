# Feed API v1

The independent Feed Service is initially a stateless, chronological
fan-out-on-read service. It owns no database or duplicated posts. Social
owns the relationship graph; Posts owns content and attachment references.
Identity authenticates the viewer. The Feed process composes these reads.

- GET /api/v1/feed/status: process health, not dependency readiness.
- GET /api/v1/feed/timeline?limit=20&before=CURSOR: authenticated timeline.

The response is {"items":[...],"next_cursor":"..."}. Items include post ID,
author ID, body, visibility, media_ids, created_at and updated_at. Order:
created_at DESC, id DESC. The cursor is opaque base64url of the timestamp
and ID; use next_cursor as before on the next request. Empty next_cursor
ends pagination. Limit is 1–50, default 20.

The timeline includes the viewer's own posts, public posts by followed
accounts or friends, and friends-only posts by accepted friends. It excludes
other accounts' private posts, strangers, and blocked relationships in either
direction. Pending friend requests alone confer no access. Social is queried
again before returning a page to exclude relationships that changed during
selection. Filtered pages may be shorter or empty despite a next_cursor.
Post visibility is evaluated in the Posts query, and current permissions
are checked again when downloading attachments via existing Posts endpoints.
The reads are not a distributed transaction: concurrent post edits/deletion
or relationship changes after the last check may race with delivery. No cache.
Pagination is not a snapshot across requests.

The initial graph is bounded to 1000 distinct other authors (not counting
the viewer). Exceeding that limit yields 409 feed_graph_limit rather than
silently omitting authors. This is a deliberate development limit pending
a scalable materialized feed. No ranking, recommendation, trending content,
or anonymous timeline. Rate limits: 30 requests/min/account, 60/min/peer
at Gateway, 16 concurrent timeline requests per Feed process, 4-second
overall dependency deadline. Invalid session 401, bad cursor/limit 400,
dependency failure 503. Internal routes are not publicly routed.

## Native setup

Generate three independent random 32-byte hexadecimal keys. Add feed to
IDENTITY_SERVICE_KEYS, SOCIAL_SERVICE_KEYS, POSTS_SERVICE_KEYS respectively
without replacing existing service credentials. Configure FEED_IDENTITY_KEY,
FEED_SOCIAL_KEY and FEED_POSTS_KEY to the corresponding keys in Feed.
IDENTITY_URL, SOCIAL_URL and POSTS_URL default to loopback ports 8081, 8083,
8084. Restart the configured services. Start:

    go run ./services/feed/cmd/feed

FEED_ADDR defaults to 127.0.0.1:8086. Gateway FEED_URL defaults to
http://127.0.0.1:8086. No Docker or additional PostgreSQL database required.
Use TLS for remote internal clients; do not publicly expose the stack.
