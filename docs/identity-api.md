# Identity API v1

All client requests use the gateway on http://127.0.0.1:8080. POST register/login accepts application/json with email and password. Passwords require at least 12 Unicode code points on registration and are limited to 1024 UTF-8 bytes. Email is normalized to lowercase. Email verification is explicit; unverified accounts may log in but cannot recover their passwords by email.

| Method | Path | Response |
|---|---|---|
| GET | /api/v1/identity/status | 200 or 503 |
| POST | /api/v1/identity/register | 201 account, 400 invalid input, 409 conflict |
| POST | /api/v1/identity/login | 200 bearer token, 401 invalid credentials |
| GET | /api/v1/identity/me | 200 account, 401 invalid session |
| POST | /api/v1/identity/logout | 204 (idempotent for a well-formed token), 401 malformed token |
| POST | /api/v1/identity/logout-all | 204 all sessions revoked, 401 invalid or expired session |

Account: {"id":"opaque identifier","email":"name@example.com","email_verified":false}.
Login adds access_token, token_type, expires_at and account. Send Authorization: Bearer TOKEN for me, logout and logout-all. Errors are JSON with an error code from the handler; gateway-generated 404/405 may be plain text. Other errors include 415, 429, 502, 503.

Password hashing: PBKDF2-HMAC-SHA256 with random 16-byte salt and 600,000 iterations. Tokens are 32 random bytes encoded as base64url; only SHA-256 digests are stored. Sessions expire after 24 hours and logout revokes the current token. A local concurrency cap limits password hashing. The gateway limits login to 20 requests/minute and registration to 5/minute per direct peer IP (IPv6 /64); Identity limits login to 10 requests/5 minutes per normalized email. All attempts count, including successful ones. Exceeded limits return 429 and Retry-After. Counters are in-memory per process and reset on restart; distributed rate limits and trusted reverse-proxy handling are pending. Account-level throttling can temporarily affect legitimate users under targeted abuse. Registration conflict reveals account existence; production registration policy is pending. Expired sessions are purged on startup and every 15 minutes. Logout-all revokes existing sessions for the authenticated account, not concurrent or future logins. Do not log bearer tokens or credentials. TLS is required outside local development.

## Email verification and password recovery

All four endpoints are POST and require configured SMTP. Without SMTP they return 503.

| Path (prefix /api/v1/identity/) | Input | Success |
|---|---|---|
| email/verification/request | Authorization: Bearer TOKEN | 202 |
| email/verification/confirm | JSON token | 204 |
| password/reset/request | JSON email | 202 |
| password/reset/confirm | JSON token, password | 204 |

Verification tokens expire after 24 hours; reset tokens after 30 minutes. Tokens are random, hashed at rest, single-use and purpose-bound; a new issued token replaces the old one. Reset is limited to verified email addresses. Reset increments the credential version and revokes existing sessions, preventing an in-flight login using the old credential from creating a session after reset. An invalid, expired or consumed token returns 400. The worker sends a code, not a frontend link. No code is returned by the API.

The gateway applies a combined 15 requests/minute per peer IP for these endpoints; issuance is limited to 3 requests/15 minutes per email and purpose. Request responses do not indicate whether an account exists. The email job queue is bounded and in-memory, with no delivery guarantee, retry or persistence across restarts; 202 means accepted or suppressed, not delivered. A full queue returns 503. Expired action tokens are purged alongside sessions.

Set IDENTITY_SMTP_ADDR (host:port), IDENTITY_SMTP_FROM (bare email), IDENTITY_SMTP_MODE (starttls by default, or tls for implicit TLS), and optionally IDENTITY_SMTP_USER and IDENTITY_SMTP_PASSWORD together. TLS 1.2 or newer is mandatory; certificate validation remains enabled. Keep secrets outside Git. SMTP delivery and recovery policy require deployment validation.

## Roles and permissions (RBAC)

All accounts implicitly have the user role. Verified accounts can additionally receive admin and moderator. Admin includes identity.roles.manage, administration.access and moderation.access. Moderator includes moderation.access only; user includes account.self. These are authorization capabilities for future services, not implemented administration/moderation functionality.

| Method | Path (prefix /api/v1/identity/) | Input |
|---|---|---|
| GET | permissions | Bearer token; returns account_id, roles, permissions |
| POST | roles/grant | Bearer token and JSON account_id, role |
| POST | roles/revoke | Bearer token and JSON account_id, role |

Role assignment requires an active verified administrator session. Target must be verified to receive staff roles. Public registration never grants staff roles. Administrators cannot change their own roles; only admin and moderator are mutable through the API. A successful no-op returns 204 without a duplicate audit record. Actual changes and bootstrap are recorded in role_audit. Effective permissions are resolved from the database on every access; clients must not use cached permissions as authority. Custom role/permission management, audit queries remain pending. Internal session introspection is documented in service-auth.md.

Initialize the first administrator locally, after registering and verifying the account and obtaining its ID from the account response:

    go run ./services/identity/cmd/bootstrap-admin ACCOUNT_ID

Use the same IDENTITY_DATABASE_URL as the Identity service. Bootstrap may succeed only once per database and is not an HTTP endpoint. Confirm that the account belongs to the intended administrator before running it. This is an operator-only command, not an end-user installation flow.

## Two-factor authentication (TOTP)

Set IDENTITY_MFA_KEY to a securely generated, standard base64-encoded 32-byte key. Store and back it up separately from the database and Git; all Identity replicas must use the same key. No automatic key rotation exists yet. Without the key enrollment is unavailable and MFA-enabled login fails closed. Losing the key prevents normal MFA access, including recovery-code login.

Verified accounts can enroll optionally. All enrollment endpoints require a live bearer session and current password.

| Method | Path (prefix /api/v1/identity/) | JSON input |
|---|---|---|
| POST | mfa/setup | password |
| POST | mfa/confirm | password, code |
| POST | mfa/disable | password, code |

Setup returns a base32 secret and otpauth URI for an authenticator app; pending enrollment expires in 10 minutes. Confirm using a six-digit TOTP code. Confirm returns ten single-use recovery codes (32 lowercase hex characters each), only once, and revokes all sessions. Login again with email, password and code (TOTP or recovery code). Missing factor returns 401 mfa_required, invalid or replayed factor returns 401 invalid_mfa_code. TOTP uses HMAC-SHA1, 30-second periods and a one-step clock skew allowance; accepted counters must strictly increase. The enrollment confirmation code itself cannot be replayed for login. Wait for the next code. Disable requires password and valid factor and revokes all sessions. Password reset preserves MFA and clears pending enrollment. Account responses include mfa_enabled.

Secrets are encrypted with AES-256-GCM and bound to account ID; recovery codes are hashed. Factor consumption and session creation are atomic. Setup, confirm and disable are limited to 10 requests/5 minutes per account and share the existing gateway action limit. Never log setup URIs, secrets, codes or recovery codes. Keep server clocks synchronized. MFA is optional even for staff at this stage; mandatory staff MFA, recovery-code regeneration, operator-assisted account recovery and key rotation are pending. Do not expose publicly.
