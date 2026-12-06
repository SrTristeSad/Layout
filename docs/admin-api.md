# Administration API v1

The Administration Service runs independently on port 8090. Account state and
status audit remain in Identity, where changes can be committed atomically with
session revocation. No separate admin database is needed for this stage.
All account operations require a valid session and the Identity permission
identity.accounts.manage (assigned to verified platform admins). Identity also
requires the dedicated admin service key; a key alone cannot act as an admin.

Prefix: /api/v1/admin

| Method | Path | Operation |
|---|---|---|
| GET | /status | Process liveness |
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
No central aggregated audit, global settings, platform statistics, account
deletion, custom roles, or administrative UI yet. This is not a production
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
