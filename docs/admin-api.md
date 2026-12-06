# Administration API v1

The Administration Service runs independently on port 8090. Account state and
status audit remain in Identity, where changes can be committed atomically with
session revocation. Global settings and their audit are now stored separately in layout_admin.
All account operations require a valid session and the Identity permission
identity.accounts.manage (assigned to verified platform admins). Identity also
requires the dedicated admin service key; a key alone cannot act as an admin.

Prefix: /api/v1/admin

| Method | Path | Operation |
|---|---|---|
| GET | /status | Admin database readiness |
| GET | /accounts?limit=20&after=ID | Accounts, including suspended accounts |
| PUT | /accounts/{id}/status | Suspend/reactivate |
| GET | /audit/accounts?limit=20&before=SEQ | Status history |

Status body: {"suspended":true,"reason":"Policy violation"}.
Use false to reactivate. Reason is required, 1–500 characters, no control
characters. Self-suspension and staff account suspension are forbidden:
revoke staff assignments explicitly through existing Identity role management
first. Staff protection shares the role-management transaction lock. A no-op
status request returns 204 without another audit entry. Status changes rotate
credential_version, revoke all sessions, clear pending MFA enrollment and
delete outstanding verification/reset tokens. Existing MFA enrollment and
password remain. Suspended accounts cannot authenticate or receive staff roles;
reactivation requires fresh login. Social/Chat account existence checks treat
suspended accounts as unavailable. Existing posts, profiles and history are
not deleted or globally hidden. Other services reject subsequent requests
using revoked sessions; existing in-flight requests may complete. WebSocket
streams close at their next session check.

Account listing contains ID, email, verified status, staff flag, suspended
status, creation time. No password hashes, MFA secrets or session tokens.
Limit 1–50, default 20. List uses lexicographic ID; audit uses descending
sequence, with next_cursor for pagination. Audit records actor, target,
new suspended flag, reason and timestamp. Protect this personal data.
Role grants/revocations retain their existing separate Identity audit.
No central aggregated audit, account deletion, custom roles, or administrative UI yet. This is not a production
deployment. Administration limits 30 requests/minute globally per process,
8 concurrent requests, 4-second dependency timeout; Gateway limits 30/minute
per peer. Identity rechecks live authorization on each operation.

## Native setup

Add a distinct admin random 32-byte hexadecimal key to IDENTITY_SERVICE_KEYS.
Set ADMIN_IDENTITY_KEY to the matching key in Administration. Restart Identity
to apply its migration and credentials.

    go run ./services/admin/cmd/admin

ADMIN_ADDR defaults to 127.0.0.1:8090 and Gateway ADMIN_URL to
http://127.0.0.1:8090. IDENTITY_URL defaults to http://127.0.0.1:8081.
No Docker. Do not expose internal service listeners.

## Global settings

The Admin database owns a singleton configuration and its change history.
Create a dedicated PostgreSQL role and database:

    CREATE ROLE layout_admin LOGIN;
    \password layout_admin
    CREATE DATABASE layout_admin OWNER layout_admin;

Set ADMIN_DATABASE_URL to the dedicated DSN. Generate a separate random
32-byte hexadecimal service key. Add gateway to ADMIN_SERVICE_KEYS in Admin
and set GATEWAY_ADMIN_KEY in Gateway to the matching value. Retain the
existing ADMIN_IDENTITY_KEY configuration. The gateway executable now
requires GATEWAY_ADMIN_KEY. Start Admin before serving normal public traffic.

| Method | Path under /api/v1/admin | Operation |
|---|---|---|
| GET | /settings | Current settings and revision |
| PUT | /settings | Replace all settings using current revision |
| GET | /audit/settings?limit=20&before=SEQ | Settings changes |
| GET | /stats/accounts | Identity account counts |

Default settings:

    {"name":"Layout","registration_enabled":true,"maintenance":false,"chat_enabled":true,"community_enabled":true,"revision":1}

All fields are required on PUT. Name is 1–80 characters, without control
characters or leading/trailing whitespace. Revision is optimistic concurrency
control; stale updates return 409. A real change increments revision and
writes actor, previous/current configuration and timestamp atomically.
No-op updates do not create another entry. Settings authorization uses
live Identity introspection and administration.access. Authorization and
the Admin database write are separate operations; concurrent role revocation
can race with an already authorized write.

GET /api/v1 now exposes name, API version and public feature flags.
The private runtime-config endpoint is Gateway-only and not publicly
forwarded. Gateway caches valid configuration for two seconds and fails
closed after expiry if unavailable. Health, administrative routes, login,
logout, account recovery, verification, MFA and session/permission inspection
remain reachable during maintenance or settings outages. Maintenance denies
other matched public API routes with 503. Registration disabled denies
POST /identity/register with 403. Chat disabled denies new conversations and
message sends; Community disabled denies creating communities and publishing
new community posts. Existing history, joining, edits and moderation remain
available when maintenance is off. Feature flags are not blanket content
removal. Existing WebSocket streams and requests already in progress are
not terminated by a settings change. Internal listeners must remain private:
the policy is enforced at Gateway, not each downstream service.

Account statistics are exact counts from Identity: total, active (not
suspended), suspended, verified, staff (explicit role assignments).
Active does not mean currently online. No tracking of activity, traffic,
revenue or content metrics is implemented yet. Counts may become expensive
at scale; this first version is intended for low-volume admin use.

Account listing now returns effective suspended (manual or live moderation hold) and administrative_suspension (manual only). Account statistics count effective suspension. PUT /accounts/{id}/status changes only the independent manual flag; it cannot release a moderation hold. See [Account penalties](moderation-api.md#account-penalties).
