# Consumer sharing boundary (#61)

The applications already share `comment.ReadBlocks`, `ReadArray`, `Decoder.ReadRow`, `Normalize`, `Sort`, response-cap helpers and `bounded.Read`. Keep the differences:
- Niconeon strict thread/fork validation and history completeness, per-profile poster tokens, persistent/offline cache, and local sidecar files.
- Desktop compatible legacy JSON merge semantics and video-scoped author identity, catalog/session-driven fetching and in-memory visible thumbnail cache.
- Both retain up to `comment.Limit` comment rows; filtered rows and partial thread responses differ and must not be silently reinterpreted.
- Startup danmaku metrics: the desktop player reuses measured keys for the current seek and view; the local player uses an opening batch. Keep each application's start gate, allocation policy and user controls.
- Image metadata header checks are shared by `thumbnail.Limits.Validate` without imposing a host, redirect, transport, byte limit, output scale or cache policy. Niconeon keeps JPEG/PNG/WebP only, 2048 max dimension, 2 MiPixels max and local cache policy. Desktop retains registered formats, 1920 max dimension and cancellation checks. All codecs registered by the existing MyGo bitmap loader are available.

The versioned library must be published before the consumers can adopt the new API without an unpublished pseudo-version or permanent replace directive. For consumer migration, keep the existing matching CI, compare retention limits and malformed data, and benchmark same synthetic streams at 2x and allocations on the same machine. It is not sufficient to compare unrelated timing targets or merely compile both apps. Do not assert matching visual results.
