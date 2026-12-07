# Layout

Independent, API-first social networking platform built as independently deployable microservices.

## Local development

Requires Go 1.25+ and a native PostgreSQL installation. No container runtime is required.

Create a dedicated PostgreSQL role and database using psql as an administrator (choose your own strong password):

```sql
CREATE ROLE layout_identity LOGIN;
\password layout_identity
CREATE DATABASE layout_identity OWNER layout_identity;
```

Set IDENTITY_DATABASE_URL in the Identity terminal. Example in PowerShell:

```powershell
$env:IDENTITY_DATABASE_URL = 'postgres://layout_identity:YOUR_PASSWORD@127.0.0.1:5432/layout_identity?sslmode=disable'
```

On Linux use export instead. URL-encode special password characters. sslmode=disable is local development only. The service applies versioned SQL migrations on startup.

Start Identity first in one terminal:

```sh
go run ./services/identity/cmd/identity
```

Start Gateway in another terminal:

```sh
go run ./gateway/cmd/gateway
```

Both services bind to loopback by default. To build standalone binaries on Windows (PowerShell):

```powershell
New-Item -ItemType Directory -Force bin | Out-Null
go build -o bin/identity.exe ./services/identity/cmd/identity
go build -o bin/gateway.exe ./gateway/cmd/gateway
```

Run `./bin/identity.exe` and `./bin/gateway.exe` in separate terminals. On Linux, use the same build commands without the `.exe` suffix. Stop services with Ctrl+C.

```sh
curl http://127.0.0.1:8080/healthz
curl http://127.0.0.1:8080/api/v1
curl http://127.0.0.1:8080/api/v1/identity/status
go test ./...
```

Gateway: GATEWAY_ADDR (default 127.0.0.1:8080), IDENTITY_URL (default http://127.0.0.1:8081).
Identity: IDENTITY_ADDR (default 127.0.0.1:8081).

## Architecture

Clients -> gateway -> identity service. Services run as separate native processes. See docs/architecture.md.

Registration, password authentication and revocable 24-hour bearer sessions, logout-all, expired session cleanup, process-local rate limits, email verification, password recovery, built-in RBAC and optional TOTP MFA are implemented. See docs/identity-api.md. PostgreSQL integration tests require IDENTITY_TEST_DATABASE_URL pointing to a disposable database. gRPC, event transport, distributed rate limiting and production TLS are pending. Do not deploy publicly.

No proprietary third-party source is included. Commercial licensing is pending; no open-source license is granted.

Optional SMTP configuration enables email verification and password recovery; see docs/identity-api.md. Without SMTP these endpoints return 503.

Initialize the first administrator locally after email verification with `go run ./services/identity/cmd/bootstrap-admin ACCOUNT_ID`; see docs/identity-api.md.

Set a stable, securely generated base64-encoded 32-byte `IDENTITY_MFA_KEY` to enable two-factor enrollment. See docs/identity-api.md for enrollment and recovery details.

Internal session introspection is available for configured services through `IDENTITY_SERVICE_KEYS`. See [internal service authentication](docs/service-auth.md). This endpoint is not exposed by the public gateway.

The User Service (port 8082) provides authenticated profile creation, editing, lookup and search with a separate PostgreSQL database. Configure `USERS_DATABASE_URL`, `USERS_IDENTITY_KEY` and Identity's `IDENTITY_SERVICE_KEYS`, then run `go run ./services/users/cmd/users`. See [Users API](docs/users-api.md).

The Social Service (port 8083) owns follows, friendships and blocks. Configure `SOCIAL_DATABASE_URL`, `SOCIAL_IDENTITY_KEY` and Identity's `IDENTITY_SERVICE_KEYS`, then run `go run ./services/social/cmd/social`. See [Social API](docs/social-api.md) for the privacy and blocking boundaries.

The Post Service (port 8084) owns text posts, comments and reactions. Configure its own database and credentials for Identity and Social. See [Posts API](docs/posts-api.md) for native setup and privacy boundaries.

The Media Service (port 8085) provides owner-only JPEG/PNG uploads and downloads with local storage and its own PostgreSQL database. Configure `MEDIA_DATABASE_URL`, `MEDIA_IDENTITY_KEY`, Identity's service keyring and `MEDIA_STORAGE_DIR` outside the repository. See [Media API](docs/media-api.md).

Images can be attached to posts and profiles using separate service credentials. See [Media attachments](docs/attachments.md) for setup, access checks and file lifecycle limits.

The stateless Feed Service (port 8086) combines Social and Posts reads into a chronological authenticated timeline. See [Feed API](docs/feed-api.md) for the three service keys and native startup. No separate database is needed yet.

The Chat Service (port 8087) provides one-to-one text messaging with its own PostgreSQL database. Configure `CHAT_DATABASE_URL`, `CHAT_IDENTITY_KEY` and `CHAT_SOCIAL_KEY`. See [Chat API](docs/chat-api.md) for native startup, privacy and delivery boundaries.

Chat supports resumable conversation WebSocket streams and ascending REST synchronization. See [Chat API](docs/chat-api.md#realtime-conversation-stream); set `CHAT_WS_ORIGINS` for browser origins.

Chat streams include conversation-scoped presence and typing state, with local wakeups after committed writes and database polling fallback. See [Chat API](docs/chat-api.md#conversation-presence-and-typing).

The Notification Service (8088) owns the recipient inbox, read state and preferences; Chat publishes durable outbox events. See [Notification API](docs/notifications-api.md) for native setup and integration boundaries.

Posts and Social now also publish durable notification events. Notifications requires `NOTIFICATIONS_SOCIAL_KEY` for bilateral block filtering; see [Notification API](docs/notifications-api.md#posts-and-social-integration).

The Community Service (8089) provides groups and pages, membership approval and community roles. See [Community API](docs/community-api.md) for native setup and current boundaries.

Community posts and timelines, bans and page publishing permissions are integrated with Posts; configure `COMMUNITY_SERVICE_KEYS` and `POSTS_COMMUNITY_KEY` as described in [Community API](docs/community-api.md#community-publishing-and-bans).

Community administration includes avatars/covers, transfer, reversible archiving, counters, audit and post hiding/restoration. See [Community administration](docs/community-api.md#administration-and-media).

Administration Service (8090) provides account listing, suspension/reactivation and status audit via Identity. See [Administration API](docs/admin-api.md).

Admin now requires `ADMIN_DATABASE_URL`; configure `ADMIN_SERVICE_KEYS` with a dedicated gateway key and `GATEWAY_ADMIN_KEY` in Gateway. Start Admin before normal API traffic. See [Global settings](docs/admin-api.md#global-settings).

Moderation Service (8091) provides authenticated reports, staff review queues, case assignment, warnings, appeals and audit. Configure `MODERATION_DATABASE_URL` and `MODERATION_IDENTITY_KEY`; see [Moderation API](docs/moderation-api.md).

Moderation supports global post holds and reversal with durable delivery. Configure `MODERATION_POSTS_KEY` and `POSTS_SERVICE_KEYS`; see [global enforcement](docs/moderation-api.md#global-post-enforcement).

Moderation now supports temporary and indefinite account holds with independent manual suspension and SQL-based expiry in Identity. See [Account penalties](docs/moderation-api.md#account-penalties), including the current appeal limitations.

Restricted appeal authentication allows suspended users to contest their own warnings without normal network access. See [restricted appeal sessions](docs/moderation-api.md#restricted-appeal-sessions).

Moderation now captures authorized post-text evidence with 90-day retention and produces anonymous system decision notifications via a durable outbox. See [evidence and decision notifications](docs/moderation-api.md#evidence-and-decision-notifications).

Payment Service (8092) implements nonredeemable test credits, wallet balances, idempotent transfers, audited administrative grants/revocations and an append-only ledger. Start only with `PAYMENTS_TEST_MODE=true` and a dedicated test database. See [Payments API](docs/payments-api.md). No real money is implemented.

Payments now supports immutable text products and prepaid subscription plans, atomic test-credit purchases and product-scoped entitlements. See [Digital catalog](docs/payments-api.md#digital-catalog). Paid social posts and media remain separate.
