# Architecture

Decision: microservices from inception, in a monorepo. Each service has its own executable, runtime configuration, internal code and future data ownership. Shared packages contain infrastructure utilities only, not domain logic.

## Implemented
- Gateway: public HTTP routes and an explicit reverse proxy route to identity.
- Identity: internal health/status endpoints, no authentication yet.
- Independent container images and local Compose deployment.

## Planned
- Identity owns credentials, sessions and authentication.
- Users owns profiles; social owns relationships; posts owns content; feed owns distribution.
- Media, chat, notifications, administration, moderation, payments and communities follow independently.
- External REST/OpenAPI; internal gRPC and NATS JetStream are proposed for subsequent stages.
- PostgreSQL databases and credentials per service, potentially on one physical instance in development. No cross-service database access.
- Administrative and moderation clients will be distinct from the social web/mobile clients. Their authorization must be enforced server-side.
- Service authentication, TLS, rate limits, observability, migrations and automated deployment remain pending.

## Current boundary
Only the gateway is published on loopback by Compose. The status endpoint is intentionally unauthenticated; do not expose the development stack publicly. Gateway liveness is not downstream readiness.
