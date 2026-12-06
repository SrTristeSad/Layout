# Layout

Independent, API-first social networking platform built as independently deployable microservices.

## Local development

Requires Go 1.22+ or Docker Compose.

Start the two processes in separate terminals:

```sh
go run ./services/identity/cmd/identity
go run ./gateway/cmd/gateway
```

Or run `docker compose up --build`. Only the gateway is exposed on host loopback in Compose.

```sh
curl http://127.0.0.1:8080/healthz
curl http://127.0.0.1:8080/api/v1
curl http://127.0.0.1:8080/api/v1/identity/status
go test ./...
```

Gateway: GATEWAY_ADDR (default 127.0.0.1:8080), IDENTITY_URL (default http://127.0.0.1:8081).
Identity: IDENTITY_ADDR (default 127.0.0.1:8081).

## Architecture

Clients -> gateway -> identity service. Services run as separate processes and containers. See docs/architecture.md.

Authentication, persistence, gRPC and event transport are not yet implemented. Do not deploy publicly.

No proprietary third-party source is included. Commercial licensing is pending; no open-source license is granted.
