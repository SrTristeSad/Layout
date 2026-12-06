# Community API v1

Community owns its own PostgreSQL database. Groups and pages share the
initial membership model; page-specific publishing/following rules will be
added separately. All operations require an authenticated Identity session.

Prefix: /api/v1/community

| Method | Path | Operation |
|---|---|---|
| GET | /status | Database readiness |
| POST | /communities | Create group/page |
| GET | /communities | List public communities |
| GET | /communities/me | List own active communities |
| GET | /communities/{id} | Read visible community |
| PUT | /communities/{id} | Replace editable metadata |
| POST | /communities/{id}/join | Join or request membership |
| DELETE | /communities/{id}/membership | Leave or cancel request |
| GET | /communities/{id}/members | Active members |
| GET | /communities/{id}/requests | Pending requests (staff) |
| PUT | /communities/{id}/members/{member} | Membership action |

Create body: {"kind":"group","name":"Example","description":"","visibility":"private"}.
Kind group/page; name 1–100 characters; description 0–2000. Default
visibility private. Update body omits kind and requires name, description,
visibility. Only the owner may change visibility; owner/admin edit metadata.
Public metadata is accessible to authenticated accounts, private metadata
only to active members. Private joins require approval and return pending
without revealing private metadata. The join endpoint necessarily reveals
whether a supplied private ID exists. Only active members may list members.
All lists use limit 1–50 (default 20), after opaque ID, next_cursor.

Roles: owner, admin, moderator, member, pending. Creator becomes the sole
owner atomically. Public joins return member, private joins pending. Repeated
joins return current role. Owner cannot leave or be removed. Staff may
approve/reject pending requests and remove ordinary members. Only owner may
assign admin/moderator/member roles or remove other staff. Nobody may
change their own role. Membership action body: {"action":"approve"}; valid
actions approve, reject, remove, admin, moderator, member. Mutations lock
the community row so authorization and membership changes are transactional.
Changing private to public does not automatically approve pending requests.
Removal is not a ban: removed accounts may rejoin/request again.

This initial release does not yet integrate community posts, page-specific
follower semantics, member bans, audit history, owner transfer/deletion,
notifications, media, or global account blocks within communities. Do not
use community membership as authorization for Posts until the resource
integration is implemented. Existing social block behavior is unchanged.
All accounts are identified by the authenticated session, not user-supplied
identity headers. 60 requests/min/account, 5 creations/hour/account,
32 concurrent protected requests, 4-second context deadline. Gateway
120 requests/min/peer. Process-local limits.

## Native setup

    CREATE ROLE layout_community LOGIN;
    \password layout_community
    CREATE DATABASE layout_community OWNER layout_community;

Set COMMUNITY_DATABASE_URL to the dedicated DSN. Add a new community
key to IDENTITY_SERVICE_KEYS and set COMMUNITY_IDENTITY_KEY to the matching
random 32-byte hex key. Preserve existing keys. Start:

    go run ./services/community/cmd/community

COMMUNITY_ADDR defaults to 127.0.0.1:8089; Gateway COMMUNITY_URL defaults
to http://127.0.0.1:8089. IDENTITY_URL defaults to http://127.0.0.1:8081.
No Docker. Do not expose the development stack publicly.
