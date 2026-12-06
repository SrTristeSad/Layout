# Identity API v1

All client requests use the gateway on http://127.0.0.1:8080. POST register/login accepts application/json with email and password. Passwords require at least 12 Unicode code points on registration and are limited to 1024 UTF-8 bytes. Email is normalized to lowercase. Email ownership is not verified.

| Method | Path | Response |
|---|---|---|
| GET | /api/v1/identity/status | 200 or 503 |
| POST | /api/v1/identity/register | 201 account, 400 invalid input, 409 conflict |
| POST | /api/v1/identity/login | 200 bearer token, 401 invalid credentials |
| GET | /api/v1/identity/me | 200 account, 401 invalid session |
| POST | /api/v1/identity/logout | 204 (idempotent for a well-formed token), 401 malformed token |
| POST | /api/v1/identity/logout-all | 204 all sessions revoked, 401 invalid or expired session |

Account: {"id":"opaque identifier","email":"name@example.com"}.
Login adds access_token, token_type, expires_at and account. Send Authorization: Bearer TOKEN for me, logout and logout-all. Errors are JSON with an error code from the handler; gateway-generated 404/405 may be plain text. Other errors include 415, 429, 502, 503.

Password hashing: PBKDF2-HMAC-SHA256 with random 16-byte salt and 600,000 iterations. Tokens are 32 random bytes encoded as base64url; only SHA-256 digests are stored. Sessions expire after 24 hours and logout revokes the current token. A local concurrency cap limits password hashing. The gateway limits login to 20 requests/minute and registration to 5/minute per direct peer IP (IPv6 /64); Identity limits login to 10 requests/5 minutes per normalized email. All attempts count, including successful ones. Exceeded limits return 429 and Retry-After. Counters are in-memory per process and reset on restart; distributed rate limits and trusted reverse-proxy handling are pending. Account-level throttling can temporarily affect legitimate users under targeted abuse. Registration conflict reveals account existence; production registration/email verification policy is pending. Expired sessions are purged on startup and every 15 minutes. Logout-all revokes existing sessions for the authenticated account, not concurrent or future logins. Do not log bearer tokens or credentials. TLS is required outside local development.
