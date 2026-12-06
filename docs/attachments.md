# Media attachments

The Media Service owns image files and metadata. Posts and Users own references
to files; no service reads another service's database. Attachment downloads
are authenticated through the resource that exposes them, not by media ID alone.

## API

Upload JPEG or PNG to POST /api/v1/media/files as before. Use the returned ID.
All requests below require a valid bearer session.

| Method | Path | JSON body |
|---|---|---|
| PUT | /api/v1/content/posts/{id}/media | {"media_ids":["FILE_ID"]} |
| GET | /api/v1/content/posts/{id}/media/{media} | none |
| PUT | /api/v1/users/profiles/me/media | {"avatar_id":"FILE_ID","cover_id":""} |
| GET | /api/v1/users/profiles/by-username/{username}/media/avatar | none |
| GET | /api/v1/users/profiles/by-username/{username}/media/cover | none |

Posts accept a replacement list of up to ten distinct IDs. An empty list
detaches all images. Create a text post first; image-only posts are not
supported. Profile media updates require both fields; empty strings detach.
Existing text/profile edits preserve media references. The response includes
media_ids, or avatar_id and cover_id. Only the owner of a resource can set its
attachments, and all referenced files must belong to that account.

Post downloads apply post visibility, friendship and blocks in either direction.
Profile downloads apply profile visibility and blocks in either direction.
The resource is rechecked after opening the file, before sending bytes.
A raw media ID remains owner-only through /api/v1/media/files/{id}/content.
Attachment responses have safe image headers, no-store and inline disposition.
Range requests are not forwarded for attachment downloads. A HEAD request is
supported through the GET routes. Cross-service authorization is a snapshot,
not a distributed transaction; concurrent changes after authorization can race.

## Configuration

Generate separate random 32-byte hexadecimal keys for each service connection.
Add posts and users to MEDIA_SERVICE_KEYS in Media. Configure POSTS_MEDIA_KEY
and USERS_MEDIA_KEY to their respective matching keys. Add users to
SOCIAL_SERVICE_KEYS while preserving posts. Configure USERS_SOCIAL_KEY to the
matching users key. MEDIA_URL and SOCIAL_URL default to loopback ports 8085
and 8083. The Users Service requires its Social key when its Media key is set.
With the Users Social key configured, ordinary profile lookup and search also
hide blocked accounts. Filtered search pages may be empty with a next_cursor.

Without optional Media credentials, attachment writes with nonempty references
and attachment downloads fail closed. Without a Users Social key, legacy
ordinary profile lookup/search retains its original behavior; non-owner
attachment access fails closed. Configure all keys for integrated development.

Media's internal GET/HEAD /internal/v1/objects/{owner}/{id} accepts only trusted
posts and users callers, checks ownership, and is not exposed by Gateway.
Those services must enforce resource-level access before requesting bytes.
Keep all internal endpoints private; TLS is required away from loopback.

## Lifecycle

Detaching an image or deleting a post does not delete the uploaded file, because
the same owner may reuse it in another resource. Deleting the file from Media
makes all existing references inaccessible (404); references may remain until
the owner edits the resource. Automatic reference reconciliation, video/audio and orphan cleanup remain pending. Image variants are generated on demand; see media-api.md.

Append `?variant=thumb`, `?variant=medium`, `?variant=large` or `?variant=original` to any attachment download. All existing authorization rules apply. Invalid variants return 400.
