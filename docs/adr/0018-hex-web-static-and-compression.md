# ADR 0018 — hex/web: embedded static assets + correct compression

> **Superseded in part by [ADR-0027](0027-web-provider-asset-mounting.md):**
> `web/provider.PublicDir` was removed. `Server.Static` remains the
> hand-authored public-files and SPA path, and `hex/web/provider` now mounts a
> configured `asset.Assets` and binds it as `"assets"`. The rest of this ADR
> stands.

- **Status:** Accepted
- **Provenance:** drafted in the `wiki` repo's engine plan; moved here on acceptance (Track-1 plan material now lives only in this repo). Plan docs live in `.backlog/docs/zine/`.
- **Package:** `github.com/jordanbrauer/hex/web`
- **Tracker:** TASK-37 (static assets), TASK-38 (compression) — split from TASK-19

## Decision

`hex/web` gained two capabilities it lacked, both generic:

### 1. Embedded static asset serving

- Serve static assets from an `fs.FS` (not only an OS path), so a
  self-contained binary can ship its CSS/JS/images via `embed.FS`.
- Configurable mount prefix (default `/static/`) and `Cache-Control`
  (`immutable` for hashed assets, `no-cache` revalidate otherwise).
- Optional **SPA fallback**: unmatched routes serve a configured index file
  instead of 404, when enabled.

```go
type StaticOptions struct {
	FS         fs.FS
	Prefix     string        // default "/static/"
	Cache      string        // default "no-cache"; "immutable" for hashed assets
	SPAFallback string       // optional index file within FS
}
func (s *Server) Static(o StaticOptions) // mounts on the echo instance
```

The existing OS-path `PublicDir` behavior remains for dev.

### 2. Correct, streaming-safe response compression

Replaced the ad-hoc compression with an implementation that:

- Sets `Vary: Accept-Encoding` and only one `Content-Encoding`.
- **Does not pre-set `Content-Encoding` before the handler runs.** Header is
  committed only once a body byte is written, after the handler's status is
  known — so an error response never carries a stale `br`/`gzip` header.
- **Passes `Flush` (and `Hijack`) through** to the underlying writer so SSE /
  streamable endpoints (MCP `GET /mcp`) flush incrementally.
- Skips compression for small bodies and for streamed/`text/event-stream`
  responses.
- Pools writers; respects `HEAD`/`204`/`304`.

## Context

The `wiki` prototype hit concrete bugs that are generically `hex/web`'s to
avoid:

- **Static assets un-embeddable.** `web` served `echo.Static("/", PublicDir)`
  from the real filesystem only, so a single-binary deploy could not embed its
  assets. The prototype leaned on `//go:embed all:dist` + a union FS with a
  custom handler to work around it.
- **Broken compression on errors.** The middleware chain was
  `withLogging(withRecover(withCompression(mux)))`. Compression set
  `Content-Encoding: br` *before* the handler ran; a panic unwound to
  `withRecover`, which wrote a plaintext 500 that still advertised `br` →
  corrupt response.
- **SSE could not stream.** The compression `ResponseWriter` did not forward
  `Flush`, so `GET /mcp` (SSE) buffered when the client negotiated br/gzip.
- **No cache busting; sourcemap leak.** Fixed `/static/app.css` URLs with
  `no-cache`, and a 376 KB `.js.map` shipped and served in prod.

These are framework-level correctness issues that every hex app would otherwise
reinvent (and get subtly wrong). They belong in `hex/web`, described by an ADR.

## Consequences

- Self-contained single-binary deploys work without a bespoke static handler.
- Streaming endpoints (MCP, future SSE) work under compression.
- Error responses are never corrupt.
- Hashed-asset immutable caching becomes available, enabling cache busting.
- Consumers should exclude sourcemaps / dev artifacts from the embedded FS.
- `hex/web`'s middleware docs must state the header-commit rule so future
  middleware doesn't reintroduce the pre-set-encoding bug. Stated in
  `web/middleware.go` and the `web` package doc (TASK-83).
