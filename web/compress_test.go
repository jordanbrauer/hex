package web_test

import (
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/web"
)

var longJSON = `{"data":"` + strings.Repeat("hex-framework-", 100) + `"}`

// serveCompressed issues one request against a compression-enabled server
// with the given handler and request headers.
func serveCompressed(t *testing.T, handler echo.HandlerFunc, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()

	srv := web.New(web.Options{Compression: true})
	srv.Echo().GET("/x", handler)

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	return rec
}

func gunzip(t *testing.T, r io.Reader) string {
	t.Helper()

	gz, err := gzip.NewReader(r)
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}

	data, err := io.ReadAll(gz)
	if err != nil {
		t.Fatalf("gunzip: %v", err)
	}

	return string(data)
}

func TestCompress_gzipsWhenClientAcceptsIt(t *testing.T) {
	rec := serveCompressed(t, func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"data": strings.Repeat("hex-framework-", 100)})
	}, map[string]string{"Accept-Encoding": "gzip"})

	if enc := rec.Header().Get("Content-Encoding"); enc != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", enc)
	}

	if vary := rec.Header().Get("Vary"); !strings.Contains(vary, "Accept-Encoding") {
		t.Errorf("Vary = %q, want Accept-Encoding", vary)
	}

	if got := gunzip(t, rec.Body); !strings.Contains(got, "hex-framework-") {
		t.Errorf("decompressed body = %.40q…, want the JSON payload", got)
	}
}

func TestCompress_passesThroughWhenClientDoesNotAcceptGzip(t *testing.T) {
	rec := serveCompressed(t, func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"data": strings.Repeat("x", 2000)})
	}, nil)

	if enc := rec.Header().Get("Content-Encoding"); enc != "" {
		t.Errorf("Content-Encoding = %q, want identity", enc)
	}

	if vary := rec.Header().Get("Vary"); !strings.Contains(vary, "Accept-Encoding") {
		t.Errorf("Vary = %q, want Accept-Encoding even for identity responses", vary)
	}

	if rec.Body.Len() == 0 {
		t.Error("empty body")
	}
}

func TestCompress_errorResponsesAreNeverCorrupt(t *testing.T) {
	// The handler errors before writing anything; echo's centralized
	// error handler writes the 500 AFTER the middleware chain unwinds.
	// The response must not advertise an encoding its plaintext body
	// doesn't have — the exact bug ADR-0018 records.
	rec := serveCompressed(t, func(c *echo.Context) error {
		return errors.New("kaboom")
	}, map[string]string{"Accept-Encoding": "gzip"})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}

	if enc := rec.Header().Get("Content-Encoding"); enc != "" {
		t.Errorf("Content-Encoding = %q on error response, want none (corrupt-response bug)", enc)
	}

	if !strings.Contains(rec.Body.String(), "Internal Server Error") {
		t.Errorf("body = %q, want the plaintext 500", rec.Body.String())
	}
}

func TestCompress_serverSentEventsStreamUncompressedAndFlushed(t *testing.T) {
	rec := serveCompressed(t, func(c *echo.Context) error {
		c.Response().Header().Set("Content-Type", "text/event-stream")
		c.Response().WriteHeader(http.StatusOK)

		_, _ = c.Response().Write([]byte("data: one\n\n"))
		if f, ok := c.Response().(http.Flusher); ok {
			f.Flush()
		}
		_, _ = c.Response().Write([]byte("data: two\n\n"))
		if f, ok := c.Response().(http.Flusher); ok {
			f.Flush()
		}

		return nil
	}, map[string]string{"Accept-Encoding": "gzip"})

	if enc := rec.Header().Get("Content-Encoding"); enc != "" {
		t.Errorf("Content-Encoding = %q on SSE, want none", enc)
	}

	if !rec.Flushed {
		t.Error("Flush did not pass through to the underlying writer")
	}

	if got := rec.Body.String(); got != "data: one\n\ndata: two\n\n" {
		t.Errorf("body = %q, want both events verbatim", got)
	}
}

func TestCompress_flushPassesThroughWhileCompressing(t *testing.T) {
	rec := serveCompressed(t, func(c *echo.Context) error {
		c.Response().Header().Set("Content-Type", "application/json")
		c.Response().WriteHeader(http.StatusOK)

		_, _ = c.Response().Write([]byte(`{"chunk":`))
		if f, ok := c.Response().(http.Flusher); ok {
			f.Flush()
		}
		_, _ = c.Response().Write([]byte(`"two"}`))

		return nil
	}, map[string]string{"Accept-Encoding": "gzip"})

	if enc := rec.Header().Get("Content-Encoding"); enc != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", enc)
	}

	if !rec.Flushed {
		t.Error("Flush did not reach the underlying writer mid-stream")
	}

	if got := gunzip(t, rec.Body); got != `{"chunk":"two"}` {
		t.Errorf("decompressed = %q, want the full chunked body", got)
	}
}

func TestCompress_skipsSmallDeclaredBodies(t *testing.T) {
	rec := serveCompressed(t, func(c *echo.Context) error {
		c.Response().Header().Set("Content-Length", "5")

		return c.String(http.StatusOK, "small")
	}, map[string]string{"Accept-Encoding": "gzip"})

	if enc := rec.Header().Get("Content-Encoding"); enc != "" {
		t.Errorf("Content-Encoding = %q for 5-byte body, want identity", enc)
	}

	if rec.Body.String() != "small" {
		t.Errorf("body = %q, want small", rec.Body.String())
	}
}

func TestCompress_skipsNoContentResponses(t *testing.T) {
	rec := serveCompressed(t, func(c *echo.Context) error {
		return c.NoContent(http.StatusNoContent)
	}, map[string]string{"Accept-Encoding": "gzip"})

	if enc := rec.Header().Get("Content-Encoding"); enc != "" {
		t.Errorf("Content-Encoding = %q on 204, want none", enc)
	}

	if vary := rec.Header().Get("Vary"); strings.Contains(vary, "Accept-Encoding") {
		t.Errorf("Vary = %q on 204, want no compression Vary", vary)
	}
}

func TestCompress_respectsHandlerChosenEncoding(t *testing.T) {
	rec := serveCompressed(t, func(c *echo.Context) error {
		c.Response().Header().Set("Content-Encoding", "identity")

		return c.String(http.StatusOK, strings.Repeat("y", 2000))
	}, map[string]string{"Accept-Encoding": "gzip"})

	if enc := rec.Header().Get("Content-Encoding"); enc != "identity" {
		t.Errorf("Content-Encoding = %q, want the handler's own identity", enc)
	}
}

func TestCompress_skipsIncompressibleTypes(t *testing.T) {
	rec := serveCompressed(t, func(c *echo.Context) error {
		c.Response().Header().Set("Content-Type", "image/png")

		return c.Blob(http.StatusOK, "image/png", []byte(strings.Repeat("\x89PNG", 500)))
	}, map[string]string{"Accept-Encoding": "gzip"})

	if enc := rec.Header().Get("Content-Encoding"); enc != "" {
		t.Errorf("Content-Encoding = %q for image/png, want none", enc)
	}
}

func TestCompress_disabledByDefault(t *testing.T) {
	srv := web.New(web.Options{})
	srv.Echo().GET("/x", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"data": strings.Repeat("z", 2000)})
	})

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	if enc := rec.Header().Get("Content-Encoding"); enc != "" {
		t.Errorf("Content-Encoding = %q without Options.Compression, want none", enc)
	}
}
