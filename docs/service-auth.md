# Internal service authentication

Identity exposes POST /internal/v1/session/introspect directly to configured
internal services. The public Gateway does not route this endpoint and removes
service credentials supplied by public callers.

## Configuration

Generate an independent random 32-byte hexadecimal key for each service. On
Linux use `openssl rand -hex 32`; on PowerShell:

    $bytes = New-Object byte[] 32
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    $rng.GetBytes($bytes)
    $rng.Dispose()
    $key = -join ($bytes | ForEach-Object { $_.ToString('x2') })
    $env:IDENTITY_SERVICE_KEYS = (@{users=$key} | ConvertTo-Json -Compress)

On Identity, IDENTITY_SERVICE_KEYS is a JSON object mapping service names to
keys. For example, the users service will receive its own matching key through
private runtime configuration. No real keys should be committed to Git, logs,
client-side code or shared configuration. An empty setting denies every
internal caller. A service key must never be used as a user session.

## Protocol

- Method: POST
- Path: /internal/v1/session/introspect
- X-Layout-Service: service name
- X-Layout-Service-Key: that service's 64-character lowercase hexadecimal key
- Authorization: Bearer followed by the original user session token
- Body: empty

A valid request returns 200 with account_id, roles and permissions, derived
from current Identity data. No email, password hash, MFA secret or raw token
is returned. 401 means invalid or expired user session; 403 means invalid or
missing service credentials; 429 means throttled; 503 means unavailable.
Responses are not cacheable. Limit: 1200 introspections/minute per configured
service per Identity process.

Use packages/identityclient.New(origin, serviceName, serviceKey) and
client.Introspect(ctx, authorization). Check the returned principal and
required permissions before accessing service-owned data. Invalid sessions
are distinct from service or transport failures. Both must deny access.
Do not cache the principal across requests or trust user-provided identity
headers. The response is a snapshot, not a distributed transaction; a
revocation concurrent with an already-authorized action cannot undo it.

The client enforces TLS 1.2+ for remote HTTPS, permits HTTP only on literal
loopback addresses, does not follow redirects and does not use environment
HTTP proxies. The current Identity HTTP listener itself is plaintext; keep it
bound to loopback. For multi-host deployment a private TLS reverse proxy or
native TLS listener must be configured before exposing the endpoint to other
machines. Never expose it on a public interface.

This is the initial internal HTTP authentication mechanism, not mutual TLS,
OAuth client credentials, or gRPC. All configured services currently share
the introspection capability; there is no per-service permission catalog.
Key rotation requires coordinated configuration and restart. Distributed
limits, automatic rotation, service-to-service audit and workload identity
remain pending.

The Social Service also has access to `GET /internal/v1/accounts/{id}/exists` using its own service credential. The route returns 204 for an existing account or 404 for an absent account, without exposing account attributes. Other services are denied. The Gateway does not expose this endpoint.
