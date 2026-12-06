# Community API v1

Community owns its own PostgreSQL database. Groups and pages share the
membership model; page posting is restricted to owner/admin. A page membership acts as a follow in this initial version. All operations require an authenticated Identity session.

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
| GET | /communities/{id}/bans | Banned accounts (staff) |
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

Roles: owner, admin, moderator, member, pending, banned. Creator becomes the sole
owner atomically. Public joins return member, private joins pending. Repeated
joins return current role. Owner cannot leave or be removed. Staff may
approve/reject pending requests and remove ordinary members. Only owner may
assign admin/moderator/member roles or remove other staff. Nobody may
change their own role. Membership action body: {"action":"approve"}; valid
actions approve, reject, remove, admin, moderator, member, ban, unban. Mutations lock
the community row so authorization and membership changes are transactional.
Changing private to public does not automatically approve pending requests.
Removal is not a ban: removed accounts may rejoin/request again.

Community posts are integrated through Posts. Community avatars/covers, distinct page follower semantics, audit history, owner transfer/deletion, community membership notifications and global block filtering of community metadata/member lists remain pending.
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

## Community publishing and bans

Community exposes GET /internal/v1/access/{id}/{actor} only to the posts
service with a dedicated key. Configure posts in COMMUNITY_SERVICE_KEYS,
and POSTS_COMMUNITY_KEY in Posts (matching random 32-byte hexadecimal key).
COMMUNITY_URL defaults to http://127.0.0.1:8089. The new route is not forwarded
by Gateway. A missing Posts key disables community content access.

Posts owns the content. Use /api/v1/content/communities/{id}/posts (POST
to create with {"body":"text"}, GET for chronological timeline with limit
and before cursor) and PUT /api/v1/content/communities/{id}/posts/{post_id}
to edit one's own post. Community scope is immutable and excluded from
personal timeline and personal post lists. Public community content is
readable by authenticated nonbanned accounts; private content requires active
membership, including for its author. Active members may comment/react.
Group members can publish; page owner/admin can publish official posts,
which retain the responsible account ID. Existing direct post, comment,
reaction and image routes enforce community scope and bilateral author blocks.
Existing attachment upload/association and image variants work for authorized
community posts. Author may remove own post even after losing membership;
staff removal of other authors' posts is not implemented. Historical
notifications can reference content that is no longer accessible.

Staff may ban existing ordinary members or pending applicants; only owner
can ban other staff; owner cannot be banned. Ban prevents joining, leaving
to clear the ban, reading community metadata/posts and new interactions.
Unban removes the banned membership; a fresh join is required. Staff can
unban. Banned accounts are excluded from ordinary member lists. Previous
posts remain readable to other authorized viewers. No proactive ban of
nonmembers or ban reason/audit yet. Cross-service authorization checks are
snapshots, not distributed transactions, so changes may race with in-flight
requests. Community access failures fail closed. Timeline pages may be shorter
after filtering blocked authors. No merged community/personal feed yet.

## Administration and media

All routes below use /api/v1/community/communities/{id}.

| Method | Suffix | Operation |
|---|---|---|
| PUT | /media | {"avatar_id":"FILE_ID","cover_id":""} |
| GET | /media/avatar or /media/cover | Authorized image download |
| PUT | /owner | {"account_id":"ADMIN_ID"} |
| PUT | /archive | {"archived":true} or false |
| GET | /counts | Active member count, staff-only pending/banned counts |
| GET | /audit | Owner-only action history, limit/before cursor |

Only the owner may associate their own uploaded JPEG/PNG files. Both
fields are required; empty strings detach. Images follow community visibility
and bans, support variant=thumb/medium/large/original, and recheck access
after opening. Configure community in MEDIA_SERVICE_KEYS and matching
COMMUNITY_MEDIA_KEY in Community, MEDIA_URL default 8085. Missing key
disables attaching nonempty references and downloads. Existing images are
not duplicated or transferred to another account.

Ownership may be transferred to an existing admin by the current owner.
The former owner becomes admin; media references are cleared to prevent
transferring access to the former owner's files. No file deletion.
The recipient's separate acceptance is not implemented; the caller must
intend the transfer. All role changes are serialized under the community lock.

Archive is reversible soft deletion: community metadata, member lists,
counts, media and post access are denied, and discovery/my communities
omit archived items. Owner can restore using the known ID and still read
audit. No physical deletion or content purge. Keep the community ID.
A dedicated archive listing is not available yet. Old content remains in
Posts and becomes accessible again on restore under current permissions.
Audit records create, update, membership administration transitions,
media, transfer, archive and restore in the same database transaction.
It does not record ordinary joins/leaves, metadata diffs or pre-migration
history. Audit is not cryptographically tamper-proof.

Community staff (owner/admin/moderator) may hide or restore a post via
PUT /api/v1/content/communities/{id}/posts/{post_id}/moderation with
{"hidden":true} or false. All staff may moderate any post in that community.
GET /api/v1/content/communities/{id}/moderation/audit lists hide/restore
events (limit/before). Hidden posts are excluded from the timeline and
denied via normal post, comment, reaction and image read routes. Their
author cannot edit or attach images while hidden, but may delete their own
post and remove their own reactions/comments. The moderation log is stored
in Posts with the hide/restore transaction. Hidden content itself is not
available through a staff review endpoint yet; use audit IDs to restore.
Cross-service authorization is not atomic; concurrent changes can race
with requests already authorized. Previously queued notifications remain
historical records.
