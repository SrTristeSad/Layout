# Layout

Independent, API-first social networking platform built as independently deployable microservices.

## Local development

Requires Go 1.22+. No container runtime is required.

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

Authentication, persistence, gRPC and event transport are not yet implemented. Do not deploy publicly.

No proprietary third-party source is included. Commercial licensing is pending; no open-source license is granted.
