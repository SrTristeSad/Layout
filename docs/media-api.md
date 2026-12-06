# Media API v1

The Media Service stores sanitized static JPEG and PNG images locally. It owns
file metadata in its own PostgreSQL database and uses Identity to authenticate
every file operation. Files are private to the uploading account; no public
URL is provided; authorized attachment access is available through Posts and Users.

Prefix: /api/v1/media

| Method | Path | Operation |
|---|---|---|
| GET | /status | Database readiness |
| POST | /files | Upload raw JPEG or PNG bytes |
| GET | /files/me | List own files |
| GET | /files/{id} | Read own file metadata |
| GET | /files/{id}/content | Download own image |
| DELETE | /files/{id} | Remove own file |

Upload requires Content-Type image/jpeg or image/png and Authorization:
Bearer TOKEN. Send binary body, not multipart or base64.

    curl -H "Authorization: Bearer TOKEN" -H "Content-Type: image/png" --data-binary @photo.png http://127.0.0.1:8080/api/v1/media/files

Returns 201 with ID, owner ID, MIME, byte count, dimensions, SHA-256 of stored
bytes and creation timestamp. Original filename is not used. Images are
decoded, dimension-checked and re-encoded (JPEG quality 88 or PNG), dropping
original EXIF and other metadata; EXIF orientation is not applied. Animated
images, SVG, video, audio and other formats are not supported. The result may
look different from the original due to JPEG recompression or orientation.

Limits: input 8 MiB, output 24 MiB, 4096 pixels per side, 12 million pixels
total; two concurrent uploads per instance, five uploads/minute per account,
60 file requests/minute per account, 200 files and 256 MiB stored per account.
Gateway 120 requests/minute per peer. Rate limits are local. Quotas cover
committed metadata, not orphan files; enforce an operating-system disk quota
and monitor free space. All list pagination uses opaque ID order (limit 1–50,
default 20, after, next_cursor). Downloads support a single byte range and
use no-store, attachment disposition and nosniff. 404 conceals ownership
mismatch; 409 quota; 413 size; 415 unsupported MIME; 429 limits; 503 unavailable.

## Native setup

    CREATE ROLE layout_media LOGIN;
    \password layout_media
    CREATE DATABASE layout_media OWNER layout_media;

Set MEDIA_DATABASE_URL to the dedicated database DSN. Configure a new
media entry in Identity's IDENTITY_SERVICE_KEYS, and MEDIA_IDENTITY_KEY
to its matching random key. Set MEDIA_STORAGE_DIR to a dedicated absolute
directory outside the repository and web roots, writable only by the Media
service account. On Windows configure NTFS permissions explicitly. Do not
serve that directory directly. Back up the files and database together.

    go run ./services/media/cmd/media

MEDIA_ADDR defaults to 127.0.0.1:8085; MEDIA_URL in Gateway defaults to
http://127.0.0.1:8085. IDENTITY_URL defaults to http://127.0.0.1:8081.

Storage is abstracted behind Put/Open/Remove for future providers.
Metadata is published after file write and sync. Deletion revokes metadata
first, then attempts physical removal. Database and filesystem are not one
atomic transaction: crashes, ambiguous commits or cleanup errors may leave
orphan files. Offline reconciliation, aggregate quotas, integrity scrubbing,
malware scanning, shared storage, streaming media processing, full attachment lifecycle reconciliation remain pending. See [attachments](attachments.md) for resource-scoped access. Do not
expose this development stack publicly.

## Image variants and read integrity

Append ?variant=thumb, medium, large or original to any image download URL
(owner, post attachment, avatar or cover). Original remains the default.
The longest side is bounded to 256, 768 or 1600 pixels respectively; aspect
ratio is preserved and small images are not enlarged. Resizing uses a box
average, JPEG quality 82 or PNG preserving alpha. Variants are generated
on demand, not persisted or cached; no extra database or storage quota is
needed. They share the two-slot processing budget with uploads; 429 means
busy at the Media service (attachment proxies may return 503). Every download
including HEAD reads a bounded snapshot of the stored image and verifies
its size and SHA-256 before serving or resizing. Integrity failure returns
503; the original is not changed or repaired. This is read-time integrity
verification, not scheduled disk scrubbing. Monitor disk and CPU usage.
