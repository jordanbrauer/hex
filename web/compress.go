package web

import (
	"bufio"
	"compress/gzip"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/labstack/echo/v5"
)

// minCompressLength is the smallest declared Content-Length worth
// compressing. Responses without a declared length (chunked/streaming)
// compress regardless — buffering to decide would break streaming.
const minCompressLength = 1024

// compress returns middleware implementing ADR-0018 §2: streaming-safe
// gzip with late header commitment.
//
// The rules, learned from the wiki prototype's bugs:
//
//   - Content-Encoding is NEVER set before the handler runs. The
//     encoding decision happens when the response status is committed
//     (first body byte, explicit WriteHeader, or Flush), so an error
//     response produced after the handler unwinds is plain identity —
//     never a plaintext 500 advertising br/gzip.
//   - Vary: Accept-Encoding is set on every compressible response.
//   - Flush and Hijack pass through to the underlying writer, so SSE
//     and streamable endpoints (MCP's GET /mcp) flush incrementally.
//   - text/event-stream, HEAD, 1xx/204/304, handler-set encodings, and
//     declared-small bodies are never compressed.
func compress() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) (err error) {
			req := c.Request()
			cw := acquireCompressWriter(c.Response(), req)
			c.SetResponse(cw)

			completed := false

			defer func() {
				if completed {
					return
				}

				c.SetResponse(cw.rw)
				if cw.committed {
					cw.close()
				}

				releaseCompressWriter(cw)

				if recovered := recover(); recovered != nil {
					panic(recovered)
				}
			}()

			err = next(c)

			if err != nil && !cw.committed {
				// The handler errored without writing a body. Echo's
				// centralized error handler writes the real error
				// response after the chain unwinds — committing here
				// would send a bogus 200 (or a stale encoding) first.
				completed = true
				c.SetResponse(cw.rw)
				releaseCompressWriter(cw)

				return err
			}

			completed = true
			cw.close()
			c.SetResponse(cw.rw)
			releaseCompressWriter(cw)

			return err
		}
	}
}

var gzipPool = sync.Pool{
	New: func() any { return gzip.NewWriter(io.Discard) },
}

// compressWriter wraps the response writer, deferring the compression
// decision until the response is committed.
type compressWriter struct {
	rw        http.ResponseWriter
	request   *http.Request
	gz        *gzip.Writer
	status    int  // status passed to WriteHeader, 0 until called
	committed bool // headers forwarded to the underlying writer
	useGzip   bool // decision made at commit time
}

func acquireCompressWriter(rw http.ResponseWriter, req *http.Request) *compressWriter {
	return &compressWriter{rw: rw, request: req}
}

func releaseCompressWriter(cw *compressWriter) {
	if cw.gz != nil {
		cw.gz.Reset(io.Discard)
		gzipPool.Put(cw.gz)
		cw.gz = nil
	}
}

func (w *compressWriter) Header() http.Header { return w.rw.Header() }

func (w *compressWriter) WriteHeader(code int) {
	// Record only; forward at commit so the encoding decision can be
	// made with full knowledge of the handler's headers.
	if w.status == 0 {
		w.status = code
	}
}

func (w *compressWriter) Write(p []byte) (int, error) {
	w.commit()

	if w.useGzip {
		return w.gz.Write(p)
	}

	return w.rw.Write(p)
}

// Flush implements http.Flusher. A flush before any write signals a
// streaming response: commit now, then forward the flush so clients see
// chunks incrementally.
func (w *compressWriter) Flush() {
	w.commit()

	if w.useGzip {
		_ = w.gz.Flush()
	}

	if f, ok := w.rw.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack implements http.Hijacker for websocket-style upgrades.
func (w *compressWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.rw.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}

	w.committed = true // the connection is raw from here on

	return h.Hijack()
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (w *compressWriter) Unwrap() http.ResponseWriter { return w.rw }

// close finishes the response: commits headers if the handler never
// wrote (headers-only responses), and finalises the gzip stream.
func (w *compressWriter) close() {
	w.commit()

	if w.useGzip {
		_ = w.gz.Close()
	}
}

// commit forwards the recorded status to the underlying writer exactly
// once, deciding compression from the headers the handler has set so far.
func (w *compressWriter) commit() {
	if w.committed {
		return
	}

	w.committed = true

	status := w.status
	if status == 0 {
		status = http.StatusOK
	}

	h := w.rw.Header()

	if w.compressible(status, h) {
		h.Del("Content-Length") // no longer valid once gzipped
		h.Set("Content-Encoding", "gzip")

		w.gz = gzipPool.Get().(*gzip.Writer)
		w.gz.Reset(w.rw)
		w.useGzip = true
	}

	w.rw.WriteHeader(status)
}

// compressible reports whether this response should be gzipped. Vary is
// set for every response that differs only by Accept-Encoding.
func (w *compressWriter) compressible(status int, h http.Header) bool {
	if status < 200 || status == http.StatusNoContent || status == http.StatusNotModified {
		return false
	}

	if h.Get("Content-Encoding") != "" {
		return false // handler chose its own encoding
	}

	ct := h.Get("Content-Type")
	if strings.HasPrefix(ct, "text/event-stream") {
		return false // SSE must flush uncompressed
	}

	if !compressibleType(ct) {
		return false
	}

	if w.request.Method == http.MethodHead {
		return false
	}

	if cl := h.Get("Content-Length"); cl != "" {
		if n, err := strconv.Atoi(cl); err == nil && n < minCompressLength {
			return false
		}
	}

	h.Add("Vary", "Accept-Encoding")

	// The request check comes last so Vary is set even when this
	// particular client didn't ask for gzip.
	return requestAcceptsGzip(w.request)
}

// compressibleType reports whether a media type benefits from gzip.
// Empty types are compressed (the handler may not have sniffed yet).
func compressibleType(ct string) bool {
	if ct == "" {
		return true
	}

	mt, _, _ := strings.Cut(ct, ";")
	mt = strings.TrimSpace(mt)

	switch {
	case strings.HasPrefix(mt, "text/"):
		return true
	case mt == "application/json",
		mt == "application/javascript",
		mt == "application/xml",
		mt == "application/xhtml+xml",
		mt == "application/rss+xml",
		mt == "application/atom+xml",
		mt == "application/wasm",
		mt == "image/svg+xml":
		return true
	}

	return false
}

func requestAcceptsGzip(r *http.Request) bool {
	for _, enc := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		if strings.TrimSpace(strings.SplitN(enc, ";", 2)[0]) == "gzip" {
			return true
		}
	}

	return false
}
