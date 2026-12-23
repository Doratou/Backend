# Group gallery

Only current ACTIVE members with an ACTIVE account can read private group files. Any such member can create albums and publish their own files into any album. Only the album creator/current group owner can edit/delete published content or delete the entire album. The uploader has no independent deletion right. The owner has no access after leaving/inactivation. SETTLING/CLOSED groups and premium groups past their deadline are read-only; active members can still view/download.

Files consume the existing shared group storage. JPEG/PNG/WebP images: **10 MiB = 10,485,760 bytes** per file. MP4 video: **50 MiB = 52,428,800 bytes** per file. Generated image previews and optional video posters also consume storage. Groups start with the existing 100 MiB shared base allowance plus purchased storage; this is not a separate gallery quota.

Signed URLs expire after 15 minutes by default. Keep IDs and request fresh URLs. Previously issued URLs may stay usable until expiry/physical deletion; membership checks protect new URL issuance. These Bruno requests do not automatically set album/media identifiers; fill the Gallery variables manually.

The storage bucket must reject anonymous object reads; signed URLs cannot provide privacy if a bucket policy makes the same objects public. Decoded images are limited to 40 million pixels to bound memory use; JPEG EXIF orientation is respected in previews and returned display dimensions.

## Frontend integration

1. Log in with Auth and set galleryGroupId to a group where this user is active.
2. Create Album with title/description and items: [], or upload first and pass files through optional items.
3. Use Upload Gallery File (the existing attachment upload endpoint). Record data.id manually. Gallery uploads require group_id and are always private, even if is_public=true is requested.
4. Add Gallery Media with 1..20 objects: attachment_id, title and optional description. Each attachment must be your own, unbound, private gallery file from the same group. One invalid item rolls back the entire publication. Uploaded originals remain unbound after failure so you may retry or delete them.
5. For a video poster, optionally upload a JPEG/PNG/WebP and pass preview_attachment_id on the VIDEO item. It must also be your own unused private image from this group. A file cannot be used twice, as another original, or as another poster. Posters are not separate album items.
6. List Albums provides cards/counts/cover/creator/storage; List Gallery Media provides masonry/grid items; Get Gallery Media provides full-screen metadata and previous/next navigation.
7. PATCH preserves omitted fields. description="" clears text. cover_media_id=0 resets cover selection; absence preserves it; negative IDs are invalid. Persisted rotation is an absolute final angle, not a toggle.
8. Delete through gallery endpoints. Generic attachment deletion of bound originals/previews/posters returns 409 GALLERY_USE_MEDIA_ENDPOINT. Album deletion removes all its media. Metadata deletion and quota release commit together; physical storage deletion is durable and retried every 30 seconds if storage is unavailable.

This feature does not add image cropping, video transcoding/extraction, public sharing or notification events. MP4 is served unchanged; use browser-compatible video/audio codecs (commonly H.264/AAC). Video without a poster has preview_url=null. Original bytes are never rotated/re-encoded. Grid/masonry layout, full-screen state, upload progress and temporary viewer rotation belong to the frontend.

## Endpoint map

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/v1/groups/:groupID/gallery/albums` | List Albums |
| POST | `/api/v1/groups/:groupID/gallery/albums` | Create Album |
| GET | `/api/v1/groups/:groupID/gallery/albums/:albumID` | Get Album |
| PATCH | `/api/v1/groups/:groupID/gallery/albums/:albumID` | Update Album (Creator or Owner) |
| DELETE | `/api/v1/groups/:groupID/gallery/albums/:albumID` | Delete Album (Creator or Owner) |
| GET | `/api/v1/groups/:groupID/gallery/albums/:albumID/media` | List Gallery Media |
| POST | `/api/v1/groups/:groupID/gallery/albums/:albumID/media` | Add Gallery Media |
| GET | `/api/v1/groups/:groupID/gallery/albums/:albumID/media/:mediaID` | Get Gallery Media |
| PATCH | `/api/v1/groups/:groupID/gallery/albums/:albumID/media/:mediaID` | Update Gallery Media (Creator or Owner) |
| DELETE | `/api/v1/groups/:groupID/gallery/albums/:albumID/media/:mediaID` | Delete Gallery Media (Creator or Owner) |

See bruno/Gallery for runnable requests, complete field tables, consistent response examples and errors/manual scenarios. There are ten gallery domain routes and two convenience requests to existing attachment routes.

All gallery and attachment endpoints apply **Standard Rate Limiting** (returning `429 RATE_LIMIT_EXCEEDED` with `Retry-After` seconds when exceeded; no PoW challenge required). See `bruno/Rate Limiter (PoW)` for response headers and retry behavior.

## Database and operations

Run `go run ./cmd/migrate up` before starting the API. The migration adds gallery_albums, gallery_media and a durable gallery_file_deletions cleanup outbox. Album/media use BaseEntity soft deletion. Original/preview metadata is also soft-deleted on gallery deletion; quota excludes deleted attachment rows. No existing records are removed or rewritten by this migration.

Group rows are locked before membership, album and attachment rows, serializing publication, lifecycle, quota and deletion changes for that group. Attachment uniqueness and same-group/member composite foreign keys add database protection. Batch IDs must be unique across originals/posters; previously bound IDs cannot be republished.

Image previews are ordinary private GALLERY_IMAGE attachments, so existing quota triggers count their real sizes. They are linked as previews rather than published originals, so gallery counts exclude them. No storage balance is manually forced. On rollback, new preview objects are removed; failed removal is queued. After committed deletes, the API retries physical object cleanup every 30 seconds; keep an API replica running. Deletion is idempotent across replicas and failed work stays queued. No Redis/RabbitMQ settings/topology are modified.

## Validation

```sh
go test ./...
go vet ./...
go build ./...
```

The optional PostgreSQL integration test requires `DORATOU_GALLERY_TEST_ADMIN_URL` pointing to localhost. It creates its own `doratou_gallery_test_*` database, applies all project migrations, exercises real repositories/triggers/transactions with an in-memory object store, checks rollback/reapply, then drops ONLY its own database. It never writes fixtures into the application's current database.

```sh
go test ./internal/application/service -run TestGalleryIntegration -v -count=1
```

Media tests cover real JPEG/PNG decoding, preview resizing, MIME spoofing, unsupported/oversized files, cancellation and bounded MP4 box metadata parsing. Integration covers membership/ownership, atomic publication, concurrent duplicates, quota (including previews), cover fallback, video duration/posters, navigation, full-album deletion and durable cleanup, former-member revocation and lifecycle freeze. Video parsing validates MP4 container/track metadata; it does not transcode or certify every codec for every browser.
