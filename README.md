# Layout

Independent, API-first social networking platform.

## Development

Requires Go 1.22 or later.

```sh
go test ./...
go run ./cmd/api
```

The API listens on 127.0.0.1:8080 by default. Set LAYOUT_ADDR to override it.

- GET /healthz
- GET /api/v1

## Direction

A modular monolith with independent web, mobile, administration and moderation clients. PostgreSQL persistence, authentication and authorization are planned, not implemented.

No third-party proprietary source is included. Commercial licensing is pending; no open-source license is granted by this repository.
