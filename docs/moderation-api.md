# Moderation API v1

Moderation owns its independent PostgreSQL case database. Identity owns
live sessions and staff permissions. Posts owns content and visibility.
This stage records human decisions, not automatic sanctions.

Prefix: /api/v1/moderation

| Method | Path | Operation |
|---|---|---|
| GET | /status | Database readiness |
| POST | /reports | Submit account/post report |
| GET | /reports/me | Own report status |
| GET | /warnings/me | Own warning history and appeal status |
| POST | /warnings/{id}/appeal | Appeal own warning |
| GET | /cases?state=open | Staff queue |
| GET | /cases/{id} | Staff case detail |
| PUT | /cases/{id}/action | Staff transition |
| GET | /cases/{id}/audit | Staff case history |

Report example:

    {"target_type":"post","target_id":"POST_ID","category":"harassment","description":"Explain the issue"}

Allowed categories: spam, harassment, fraud, violence, sexual_content,
privacy, other. Description optional, max 2000 characters. Targets are
account or post IDs (32 lowercase hex). Account reports require an existing
nonsuspended account. Post reports require the reporter to be allowed to
read the post via its existing authenticated endpoint. Subject is derived
from the target or authoritative post author, not caller input. Self reports
are denied. Account reports may use a known ID even after a social block.
One active report per reporter and target; repeat after resolution is
possible, subject to process-local limits. Reports are allegations, not
proof of an infraction. A report does not hide content or suspend an account.

Reporter views expose their report ID, target, category, status and creation
time, not internal notes or staff identity. Subject warning views expose the
case ID, target, category, active flag and appeal status, without reporter
identity, allegation text, staff IDs or notes. An accepted appeal makes the
warning inactive while preserving history. There is no copied post body,
media or private content in this release. Staff can only use normal Posts
access for viewing content; an evidence capture/review mechanism is pending.

Staff requires live moderation.access permission (moderator/admin).
Queues: open (unassigned, excluding own involvement), assigned (own assigned
cases), appeals (pending, excluding own involvement and original reviewer).
Staff not personally involved may view case detail and audit by ID. Access
to reports is sensitive. Reports and queues use limit 1–50 (default 20),
after ID, next_cursor. Audit uses before sequence, descending.

Staff action body:

    {"action":"claim","note":""}
    {"action":"warn","note":"Internal justification"}

Transitions: open -> assigned (claim), assigned -> open (release), assigned
-> dismissed or warned. Only assigned reviewer may dismiss/warn/release.
No reviewer may be reporter or subject. Dismiss/warn/appeal decisions require
a nonblank note (max 2000 characters). Subject may appeal once via
POST /warnings/{id}/appeal with {"reason":"Explain the appeal"}. Another
moderator, neither reporter nor subject nor original reviewer, may use
accept_appeal or reject_appeal with an internal note. No separate appeal
assignment in this version. Case row locking serializes concurrent claims
and decisions; every state change and audit entry commit together.
An assignment can be stranded after staff revocation; admin reassignment
and case search are pending. Staff authorization is checked by live Identity
introspection before mutation; cross-service revocation can race with an
already authorized transaction. No automatic warning notifications, punitive
thresholds, global hide/suspension execution, or appeals against suspensions.
Warning records do not modify Identity or Posts. No reporter anonymity
against authorized staff; no tamper-proof or retention mechanism yet.
Limit 60 requests/minute/account, 10 report attempts/hour/account, 16
concurrent protected requests, 4-second context. Gateway 60/minute/peer.

## Native setup

    CREATE ROLE layout_moderation LOGIN;
    \password layout_moderation
    CREATE DATABASE layout_moderation OWNER layout_moderation;

Set MODERATION_DATABASE_URL to the dedicated DSN. Add moderation to
IDENTITY_SERVICE_KEYS and configure MODERATION_IDENTITY_KEY to the matching
random 32-byte hex value. Restart Identity; moderation is permitted to
perform the existing account-existence lookup. POSTS_URL defaults to
http://127.0.0.1:8084; IDENTITY_URL defaults to http://127.0.0.1:8081.

    go run ./services/moderation/cmd/moderation

MODERATION_ADDR defaults to 127.0.0.1:8091; Gateway MODERATION_URL defaults
to http://127.0.0.1:8091. Existing maintenance policy applies to moderation
routes. No Docker. Keep internal listeners private; use TLS remotely.
