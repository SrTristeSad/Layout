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

## Global post enforcement

Moderation now requires MODERATION_POSTS_KEY. Generate a distinct 32-byte
hex key; add moderation to POSTS_SERVICE_KEYS and set the matching key in
Moderation. Restart Posts and Moderation to apply migrations.

| Method | Path under /api/v1/moderation | Operation |
|---|---|---|
| GET | /cases/{id}/enforcement | Current desired state and delivery outcome |
| PUT | /cases/{id}/enforcement | {"active":true,"note":"reason"} |
| POST | /cases/{id}/requeue | {"note":"reason"} (administrator) |

Only the assigned moderator can hide the post of a warned post case, and
only if its appeal has not been accepted. A different administrator not
involved in the case can release the hold (active:false). Accepted appeals
also release active holds in the same transaction as the decision. A released
hold cannot be reimposed on the same case. The warning itself remains unless
the appeal is accepted. Admin requeue returns an assigned case to the open
queue, enabling another staff member to claim it. This is not direct assignment.

The desired state and local audit commit together. The delivery worker claims
pending commands, leases for 90 seconds, retries after temporary failures
and records applied, target_missing or conflict outcomes. The response to
PUT is the desired state, not proof of enforcement. The version and
applied_version must match and outcome must be applied to confirm delivery.
Permanent outcomes need operator review; no automatic remediation of conflict.
The Posts endpoint is private and authenticated by the Moderation service key,
not exposed by Gateway. Posts validates the post author against the subject
and stores the latest version per case. Multiple cases can hold one post:
all active holds must be released before it is globally visible again.
Out-of-order delivery and retries cannot override newer versions. Posts
updates its revision when a hold changes; ordinary post reads, timelines,
comments, reactions and attachment routes deny hidden content. Local
community restoration cannot override a global hold. Users may still
delete their own post, and original files remain separately accessible
to their uploader. Already delivered/cached content cannot be recalled.
An in-flight read can race with the enforcement commit. No global account
suspension automation, time-limited penalties, evidence capture, decision
notifications or private-content staff review yet. Existing administrative
suspension in Identity remains independent. Keep service credentials secret.

## Account penalties

The enforcement endpoint now also handles warned account cases. Only a
platform administrator who is the assigned reviewer may impose an account
penalty. A different administrator not involved in the case may release it.
POST /cases/{id}/requeue remains available before decision. An accepted
appeal releases the case hold, including account holds.

PUT /api/v1/moderation/cases/{id}/enforcement:

    {"active":true,"note":"Reviewed account violation","duration_seconds":86400}

duration_seconds is optional for account holds; omit or null for indefinite
suspension. Temporary duration is 60–31,536,000 seconds (one year).
For post holds and release requests, omit duration_seconds. Use active:false
and a reason to release a hold. The deadline is calculated at decision time
using the Moderation database clock, not delivery time; retries do not extend
it. An expired command received late records the version without revoking
sessions. The API's active field denotes the desired hold flag, not effective
suspension; an active hold with expires_at in the past is expired. The outcome
and applied_version still describe delivery, not the current effective state
of the account. Null expires_at means no automatic expiry.

The existing MODERATION_IDENTITY_KEY is now also trusted for private
versioned account enforcement commands; keep it private. Identity validates
the subject and serializes holds with role changes and administrative
suspension. Staff accounts are protected from live holds. Identity stores
per-case versions; effective access is denied when any unexpired case hold
or independent manual suspension exists. Application of a live hold revokes
sessions, rotates credential version, clears pending MFA and reset/verification
tokens. Expiry is evaluated directly by Identity SQL, without a worker.
A new login is required after access becomes available; existing credentials
and enrolled MFA remain. Synchronize database clocks across hosts.

Account warnings can be appealed using the existing authenticated route
before suspension or after login becomes available. During effective
suspension use the restricted appeal session below. The general account
report path still excludes suspended accounts. Account holds do not hide
previously published content.

## Restricted appeal sessions

| Method | Public endpoint | Purpose |
|---|---|---|
| POST | /api/v1/identity/appeals/login | Restricted authentication |
| GET | /api/v1/moderation/appeals/warnings | Own warning history |
| POST | /api/v1/moderation/appeals/warnings/{id} | Appeal own warning |
| POST | /api/v1/identity/appeals/logout | Revoke restricted token |

Login uses the same email/password and optional MFA code as ordinary login.
It is available only while a manual suspension or live case hold exists.
The response includes access_token, token_type Bearer, scope
moderation.appeal and expires_at (15 minutes). Store tokens separately from
ordinary tokens. Login shares the ordinary password-attempt limiter and
password hashing capacity; Gateway shares the IP login limit. Unknown or
ineligible credentials use the same generic invalid_credentials response.
Enrolled MFA is verified using existing replay protections/recovery codes.

Tokens are hashed in Identity's separate appeal_sessions table. One token
per account; new login revokes the previous token. Credential version,
effective suspension, expiration and token hash are checked on every
restricted introspection. An ordinary session does not authorize restricted
routes and a restricted session never grants account.self or staff roles.
Only Moderation can call the internal appeal introspection endpoint with
its existing service key. No normal profile, feed, chat, content, reports,
or staff operations are permitted. Gateway keeps these four recovery
routes available during maintenance or settings outages. All warning data
remains subject-scoped; no reporter identity or internal decision notes.
Appeals still use the same one-per-warning transition and independent reviewer.
A successful appeal releases that case hold, not other holds. This is not
a general appeal for manually suspended accounts without a moderation case.
Users without credentials or MFA recovery require an external support
channel; password recovery for suspended accounts remains unavailable.
Text evidence and decision notifications are described below. Deploy only after testing
the complete review and appeal process. Restart Identity to migrate the
restricted session table, and restart Gateway and Moderation.

## Evidence and decision notifications

New post reports capture the current text and last-updated timestamp from
the normal Posts endpoint using the reporter's bearer session. This is an
authoritative snapshot of what the reporter was permitted to read at lookup
time, not proof of an infraction. The case and snapshot commit together.
No screenshots, attachments, private messages, credentials, arbitrary
uploads or profile snapshots are copied. Older cases and account reports
have no snapshot. Changes to Posts between lookup and case creation are
not locked across services.

GET /api/v1/moderation/cases/{id}/evidence requires live moderation.access
and case-scoped authority: the assigned reviewer, an independent eligible
reviewer while an appeal is pending, or the recorded appeal reviewer.
Neither reporter nor subject may read the staff-only snapshot. Open
unassigned cases have no staff evidence access until claimed. A successful
read writes an audit entry without the body before returning the evidence.
The response contains body, post_updated_at, captured_at and expires_at.
Each snapshot expires after 90 days, including during pending appeals.
The API denies expired reads immediately; a worker removes up to 500
expired rows per minute. This does not purge audit, report text, notes,
backups or PostgreSQL storage remnants. No legal hold, encryption at
application level or configurable retention yet. Review the policy,
privacy notices, backup retention and applicable law before production.

Add moderation to NOTIFICATIONS_SERVICE_KEYS and set matching
MODERATION_NOTIFICATIONS_KEY (a distinct random 32-byte hex key) in
Moderation. NOTIFICATIONS_URL defaults to http://127.0.0.1:8088.
Restart Notifications first, then Moderation and Gateway. Decisions write
outbox events in the same local transaction: warning to the subject,
resolved report to the reporter, and accepted/rejected appeal to the
subject. Notification resource_id is the case ID; no reviewer/reporter
identity or internal note is included. A resolved report does not disclose
whether punishment occurred. Notification delivery is asynchronous and
does not certify enforcement. Preferences apply; the system event is not
a social interaction and does not depend on a moderator's block relation.
If the key is absent, new events are not queued and there is no backfill.
Suspended users still use the restricted warning/appeal history, not the
ordinary notification inbox. No enforcement-completion notifications,
email or push delivery in this stage.
