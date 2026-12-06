# Users API v1

The User Service owns profiles in its own PostgreSQL database. Register and log
in via Identity first, then create a profile explicitly. All profile operations
require an active bearer session verified by Identity. Account IDs come only
from introspection.

Prefix: /api/v1/users

| Method | Path | Result |
|---|---|---|
| GET | /status | database health |
| POST | /profiles | create own profile (201/409) |
| GET | /profiles/me | read own profile (200/404) |
| PUT | /profiles/me | replace own profile fields (200/404/409) |
| GET | /profiles/by-username/{username} | read visible profile (200/404) |
| GET | /profiles/search?q=al&limit=20&after=alex | search public profiles (200) |

Create and update accept JSON: username, display_name, bio, visibility.
Username is normalized to lowercase, 3–30 ASCII letters, digits or underscores,
unique, with reserved system names. Display name is 1–80 Unicode characters;
bio up to 500. Render both as plain text in future clients. Visibility defaults
to private on create and must be explicitly supplied on update. A private profile
is returned only to its owner and never in search. Public means visible to
authenticated users, not anonymous internet visitors.
Search matches a literal username prefix of at least two characters, returns
at most 50 items, and uses next_cursor (the last username, or empty). A username
change can affect pagination. Profile responses contain account ID, username,
display name, bio, visibility and timestamps, never email or credential data.
Profile existence may be inferred from username conflicts, even for private profiles.

Errors: 400 invalid input, 401 invalid session, 403 forbidden, 404 missing or
invisible profile, 409 duplicate account or username, 415 unsupported media,
429 local throttling, 502 gateway failure, 503 upstream unavailable. Gateway
limits to 120 requests/minute per peer and Users limits to 60/minute per account.

## Native startup

Create a separate database and login role in PostgreSQL:

    CREATE ROLE layout_users LOGIN;
    \password layout_users
    CREATE DATABASE layout_users OWNER layout_users;

Configure Identity with IDENTITY_SERVICE_KEYS containing a random key for
the service named users (see service-auth.md). Configure the User Service with
USERS_IDENTITY_KEY (matching key), USERS_DATABASE_URL (native database DSN),
IDENTITY_URL (default http://127.0.0.1:8081), and optionally USERS_ADDR (default
127.0.0.1:8082). Start with:

    go run ./services/users/cmd/users

Gateway USERS_URL defaults to http://127.0.0.1:8082. Do not reuse the Identity
database credentials. Set up TLS before multi-host deployment. Profile
privacy is profile-level only: field-level access, followers-only visibility,
account deletion coordination and username history are pending. Profile avatar and cover images, plus optional Social block checks, are documented in [attachments](attachments.md).
