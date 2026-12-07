# Architecture

Decision: microservices from inception, in a monorepo. Each service has its own executable, runtime configuration, internal code and future data ownership. Shared packages contain infrastructure utilities only, not domain logic.

## Implemented
- Gateway: public HTTP routes and explicit reverse proxy routes to identity, users, social, posts, media, feed, chat, notifications, community, admin and moderation.
- Identity: PostgreSQL-backed credentials, registration, login, opaque sessions, current account, logout, logout-all, expired session cleanup and process-local login throttling, email verification and password recovery via TLS SMTP, and RBAC with a local first-admin bootstrap and role-change audit, plus optional TOTP MFA with encrypted secrets and single-use recovery codes.
- Internal session introspection authenticated by per-service credentials, with a reusable Identity client and no direct cross-service database access.
- Users: separate PostgreSQL database, authenticated profile creation/update, username lookup, visibility and prefix search; uses Identity introspection.
- Social: independent relationship graph, follow/unfollow, friendship requests, blocks, connection lists and counts; uses authenticated Identity account lookup.
- Posts: text posts, flat comments, reactions, owner-only edits/deletion and visibility checks using Social; dedicated PostgreSQL database.
- Media: private authenticated JPEG/PNG storage, image sanitization, on-demand image variants, read-time SHA-256 integrity verification, owner quotas, local storage adapter and separate metadata database.
- Resource-scoped image attachments for Posts and Users, with authenticated Media access and optional Users block filtering.
- Chat: independent PostgreSQL database, one-to-one conversations, ordered and idempotent text messages, participant-only history, read watermarks, resumable WebSocket streams, conversation-scoped presence/typing, bounded local wakeups and social block checks.
- Notifications: independent inbox, preferences, scoped idempotent event ingestion and durable Chat, Posts and Social outbox delivery, bilateral block filtering.
- Community: groups and pages with dedicated PostgreSQL database, public/private membership, pending requests and transactional role checks, bans, community media, owner transfer, reversible archiving, audit, counters and resource-scoped publishing/moderation through Posts.
- Independent native executables and direct local execution.

## Planned
- Identity owns credentials, sessions and authentication; owns role assignments and the permission catalog; current RBAC is implemented for Identity. Future services must independently enforce authorization using the internal Identity client.
- Users owns profiles; social owns relationships; posts owns content; feed owns distribution.
- Media, chat, notifications, administration, moderation, payments and communities follow independently.
- External REST/OpenAPI; internal gRPC and NATS JetStream are proposed for subsequent stages.
- PostgreSQL databases and credentials per service, potentially on one physical instance in development. No cross-service database access.
- Administrative and moderation clients will be distinct from the social web/mobile clients. Their authorization must be enforced server-side.
- Advanced service authentication (mTLS, credential rotation), server-side TLS, distributed rate limits, observability, further migrations and automated deployment remain pending.

## Current boundary
All thirteen processes listen on loopback by default; Identity must remain on a private interface in deployments. The status endpoint is intentionally unauthenticated; do not expose the development stack publicly. Gateway liveness is not downstream readiness.

Feed: independent stateless fan-out-on-read timeline, with chronological cursor pagination and current graph checks. Posts and Social remain data owners; no new database is needed for this first version. See feed-api.md for graph limits and deployment.

Administration: independent HTTP process for account administration; account state and transactional status audit remain authoritative in Identity. Administration owns global configuration and settings audit in layout_admin; Gateway enforces a short-lived configuration snapshot. Account status and account statistics remain in Identity.

Moderation: separate case database, account/post reports, authenticated staff review, warning decisions, independent appeal reviewer and transactional case audit. Global post holds are delivered with durable versioned commands; versioned account holds use the Identity database, independent manual flags, and expiration checked on authentication. Restricted 15-minute appeal sessions are stored separately in Identity and accepted only by Moderation's own-warning and appeal routes.

Moderation evidence: bounded post-text snapshots captured using reporter access, case-scoped audited reads, expiry and batch purge. Decision events use a transactional outbox and system actor rather than disclosing staff identity.

Payments: independent test-credit ledger, balance projection, transactional debit/credit pair, idempotent operation requests and role-protected adjustments. Digital catalog and product-scoped entitlements are stored in Payments; purchases atomically transfer test credits to the creator. No social-post/media paywall, provider, fiat or cash-out yet.
