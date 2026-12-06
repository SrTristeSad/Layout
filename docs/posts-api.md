# Posts API v1

All content operations require a valid session from Identity. The author ID is
derived from that session. The Posts Service owns an independent PostgreSQL database.

Prefix: /api/v1/content

| Method | Path | Operation |
|---|---|---|
| GET | /status | Database health |
| POST | /posts | Create text post |
| GET | /posts/me | List own posts |
| GET | /posts/{id} | Read visible post |
| PUT | /posts/{id} | Replace own post |
| DELETE | /posts/{id} | Delete own post and its comments/reactions |
| POST | /posts/{id}/comments | Add flat comment |
| GET | /posts/{id}/comments | List visible comments |
| DELETE | /posts/{id}/comments/{comment} | Delete own comment or moderate own post |
| PUT | /posts/{id}/reaction | Set own reaction |
| DELETE | /posts/{id}/reaction | Remove own reaction |

Post input: body (1–5000 Unicode characters), visibility (public, friends,
private). Private is the creation default. Updates require visibility explicitly.
Public means authenticated readers, not anonymous visitors. Friends requires
accepted friendship. Blocks in either direction deny non-owner post access.
Comment bodies are 1–1000 characters. Render all bodies as plain text. Comments
from mutually blocked accounts are omitted from list results. Reaction kind is
like, love, haha, wow, sad or angry. One reaction per account per post; updating
replaces the previous reaction. Reaction read/count endpoints are not present.
A user may remove their own reaction/comment even after losing post access.
Only the owner may edit/delete a post. Deleting a post cascades locally.
Lists use limit (1–50, default 20), after (last scanned ID), next_cursor, ordered
by opaque ID rather than time. Filtered comment pages may be empty even with a
next_cursor; keep paging. Chronological feed, threaded replies, editing comments,
shares and moderation integration are pending. Image attachments are documented in [attachments](attachments.md). Post visibility is
independent of profile visibility. Privacy checks are a cross-service snapshot,
not a distributed transaction. A concurrent block may race with an already
authorized operation; new requests check current relationships. Post revision
is checked transactionally for new comments and reactions. Fail closed (503)
when Identity or Social checks are unavailable.

## Native setup

Create a distinct role and database using psql:
    CREATE ROLE layout_posts LOGIN;
    \password layout_posts
    CREATE DATABASE layout_posts OWNER layout_posts;

Configure Identity's IDENTITY_SERVICE_KEYS with a new posts key. Configure
Social's SOCIAL_SERVICE_KEYS with a different posts key. Preserve existing
credentials. Set POSTS_IDENTITY_KEY and POSTS_SOCIAL_KEY to their respective
matching values, POSTS_DATABASE_URL to the database DSN. Start:
    go run ./services/posts/cmd/posts

POSTS_ADDR and gateway POSTS_URL default to 127.0.0.1:8084 and
http://127.0.0.1:8084 respectively. IDENTITY_URL and SOCIAL_URL default to
loopback ports 8081 and 8083. Service-to-service clients require HTTPS away
from loopback. The Social internal access check is limited to authenticated
posts callers, accepts a viewer and up to 51 targets, and returns blocked
(either direction) and friends booleans. It is not routed by the Gateway.
Use independent random 32-byte hex secrets; never commit them.

Do not expose the development stack publicly.

Community posts use the separate community-scoped endpoints documented in [Community API](community-api.md#community-publishing-and-bans). Their stored visibility is private as a fail-safe; actual read permission is evaluated by Community. They never appear in the personal feed or personal post listing.

Community moderation now supports reversible hiding and an audit log in Posts. See [Community administration](community-api.md#administration-and-media).

Platform moderation uses versioned per-case holds, independent of community moderation. See [global post enforcement](moderation-api.md#global-post-enforcement). Hidden posts are excluded from personal and community feeds and ordinary direct reads.
