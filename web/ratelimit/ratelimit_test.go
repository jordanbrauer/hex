package webratelimit_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/ratelimit"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/web/ratelimit"
)

func newTestServer(t *testing.T) *web.Server {
	t.Helper()

	return web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
	})
}

func newMiddleware(t *testing.T, opts webratelimit.Options) *webratelimit.Middleware {
	t.Helper()

	mw, err := webratelimit.New(opts)
	if err != nil {
		t.Fatalf("webratelimit.New: %v", err)
	}

	return mw
}

func doRequest(srv *web.Server, method, path, remoteAddr string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.RemoteAddr = remoteAddr

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	return rec
}

func readProblem(t *testing.T, rec *httptest.ResponseRecorder) web.Problem {
	t.Helper()

	var problem web.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v\n%s", err, rec.Body.String())
	}

	return problem
}

func TestMiddleware_allowsWithinBurstAndRejectsOverLimitWith429(t *testing.T) {
	mw := newMiddleware(t, webratelimit.Options{
		Limiter: ratelimit.NewKeyed(0.1, 2, 100),
	})

	calls := 0
	srv := newTestServer(t)
	srv.Echo().Use(mw.Handler())
	srv.Echo().GET("/limited", func(c *echo.Context) error {
		calls++

		return c.String(http.StatusOK, "ok")
	})

	const addr = "203.0.113.10:4000"

	for i := 1; i <= 2; i++ {
		rec := doRequest(srv, http.MethodGet, "/limited", addr, nil)
		if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
			t.Fatalf("request %d = %d %q, want 200 ok", i, rec.Code, rec.Body.String())
		}
	}

	rec := doRequest(srv, http.MethodGet, "/limited", addr, nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("over-limit request = %d, want 429", rec.Code)
	}

	if calls != 2 {
		t.Errorf("handler calls = %d, want 2 (rejected request must not reach handler)", calls)
	}

	retryAfter, err := strconv.Atoi(rec.Header().Get(echo.HeaderRetryAfter))
	if err != nil || retryAfter < 1 {
		t.Errorf("Retry-After = %q (%v), want integer >= 1", rec.Header().Get(echo.HeaderRetryAfter), err)
	}

	if contentType := rec.Header().Get(echo.HeaderContentType); !strings.HasPrefix(contentType, "application/problem+json") {
		t.Errorf("Content-Type = %q, want application/problem+json", contentType)
	}

	problem := readProblem(t, rec)
	if problem.Status != http.StatusTooManyRequests {
		t.Errorf("problem status = %d, want 429", problem.Status)
	}

	if problem.Code != "rate_limited" || problem.Kind != "rate_limited" {
		t.Errorf("problem code/kind = %q/%q, want rate_limited/rate_limited", problem.Code, problem.Kind)
	}
}

func TestMiddleware_keysRequestsByClientIPByDefault(t *testing.T) {
	mw := newMiddleware(t, webratelimit.Options{
		Limiter: ratelimit.NewKeyed(1, 1, 100),
	})

	srv := newTestServer(t)
	srv.Echo().Use(mw.Handler())
	srv.Echo().GET("/limited", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	const (
		alice = "203.0.113.10:4000"
		bob   = "203.0.113.20:5000"
	)

	if rec := doRequest(srv, http.MethodGet, "/limited", alice, nil); rec.Code != http.StatusOK {
		t.Fatalf("alice first request = %d, want 200", rec.Code)
	}

	if rec := doRequest(srv, http.MethodGet, "/limited", alice, nil); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("alice second request = %d, want 429", rec.Code)
	}

	if rec := doRequest(srv, http.MethodGet, "/limited", bob, nil); rec.Code != http.StatusOK {
		t.Fatalf("bob first request = %d, want 200 (independent IP bucket)", rec.Code)
	}
}

func TestMiddleware_customKeySupportsUserAndRouteMethodScope(t *testing.T) {
	t.Run("user header", func(t *testing.T) {
		mw := newMiddleware(t, webratelimit.Options{
			Limiter: ratelimit.NewKeyed(1, 1, 100),
			Key: func(c *echo.Context) string {
				return c.Request().Header.Get("X-User")
			},
		})

		srv := newTestServer(t)
		srv.Echo().Use(mw.Handler())
		srv.Echo().GET("/limited", func(c *echo.Context) error {
			return c.String(http.StatusOK, "ok")
		})

		const addr = "203.0.113.10:4000"
		asAlice := map[string]string{"X-User": "alice"}
		asBob := map[string]string{"X-User": "bob"}

		if rec := doRequest(srv, http.MethodGet, "/limited", addr, asAlice); rec.Code != http.StatusOK {
			t.Fatalf("alice first request = %d, want 200", rec.Code)
		}

		if rec := doRequest(srv, http.MethodGet, "/limited", addr, asAlice); rec.Code != http.StatusTooManyRequests {
			t.Fatalf("alice second request = %d, want 429", rec.Code)
		}

		if rec := doRequest(srv, http.MethodGet, "/limited", addr, asBob); rec.Code != http.StatusOK {
			t.Fatalf("bob first request = %d, want 200 (same IP, independent user key)", rec.Code)
		}
	})

	t.Run("route and method", func(t *testing.T) {
		mw := newMiddleware(t, webratelimit.Options{
			Limiter: ratelimit.NewKeyed(1, 1, 100),
			Key: func(c *echo.Context) string {
				return c.RealIP() + ":" + c.Request().Method + ":" + c.Path()
			},
		})

		srv := newTestServer(t)
		srv.Echo().Use(mw.Handler())
		ok := func(c *echo.Context) error { return c.String(http.StatusOK, "ok") }
		srv.Echo().GET("/a", ok)
		srv.Echo().GET("/b", ok)
		srv.Echo().POST("/a", ok)

		const addr = "203.0.113.10:4000"

		if rec := doRequest(srv, http.MethodGet, "/a", addr, nil); rec.Code != http.StatusOK {
			t.Fatalf("GET /a first = %d, want 200", rec.Code)
		}

		if rec := doRequest(srv, http.MethodGet, "/a", addr, nil); rec.Code != http.StatusTooManyRequests {
			t.Fatalf("GET /a second = %d, want 429", rec.Code)
		}

		if rec := doRequest(srv, http.MethodGet, "/b", addr, nil); rec.Code != http.StatusOK {
			t.Fatalf("GET /b = %d, want 200 (different route bucket)", rec.Code)
		}

		if rec := doRequest(srv, http.MethodPost, "/a", addr, nil); rec.Code != http.StatusOK {
			t.Fatalf("POST /a = %d, want 200 (different method bucket)", rec.Code)
		}
	})
}

func TestMiddleware_appliesOnlyToAttachedRoutesAndKeepsInstancesIndependent(t *testing.T) {
	first := newMiddleware(t, webratelimit.Options{
		Limiter: ratelimit.NewKeyed(1, 1, 100),
	})
	second := newMiddleware(t, webratelimit.Options{
		Limiter: ratelimit.NewKeyed(1, 1, 100),
	})

	srv := newTestServer(t)
	ok := func(c *echo.Context) error { return c.String(http.StatusOK, "ok") }
	srv.Echo().GET("/first", ok, first.Handler())
	srv.Echo().GET("/second", ok, second.Handler())
	srv.Echo().GET("/open", ok)

	const addr = "203.0.113.10:4000"

	if rec := doRequest(srv, http.MethodGet, "/first", addr, nil); rec.Code != http.StatusOK {
		t.Fatalf("first request = %d, want 200", rec.Code)
	}

	if rec := doRequest(srv, http.MethodGet, "/first", addr, nil); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second first-route request = %d, want 429", rec.Code)
	}

	if rec := doRequest(srv, http.MethodGet, "/second", addr, nil); rec.Code != http.StatusOK {
		t.Fatalf("independent middleware request = %d, want 200", rec.Code)
	}

	for i := 0; i < 3; i++ {
		if rec := doRequest(srv, http.MethodGet, "/open", addr, nil); rec.Code != http.StatusOK {
			t.Fatalf("unattached route request %d = %d, want 200", i, rec.Code)
		}
	}
}

func TestMiddleware_worksOnBareEchoAndFailsClosedOnZeroBurst(t *testing.T) {
	t.Run("bare Echo", func(t *testing.T) {
		mw := newMiddleware(t, webratelimit.Options{
			Limiter: ratelimit.NewKeyed(1, 1, 100),
		})

		e := echo.New()
		e.GET("/", func(c *echo.Context) error {
			return c.String(http.StatusOK, "ok")
		}, mw.Handler())

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "203.0.113.10:4000"

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("first request = %d, want 200", rec.Code)
		}

		rec = httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("over-limit request = %d, want 429", rec.Code)
		}

		if rec.Header().Get(echo.HeaderRetryAfter) == "" {
			t.Error("Retry-After missing on bare Echo rejection")
		}
	})

	t.Run("zero burst cannot admit", func(t *testing.T) {
		mw := newMiddleware(t, webratelimit.Options{
			Limiter: ratelimit.NewKeyed(1, 0, 100),
		})

		srv := newTestServer(t)
		srv.Echo().GET("/limited", func(c *echo.Context) error {
			return c.String(http.StatusOK, "ok")
		}, mw.Handler())

		rec := doRequest(srv, http.MethodGet, "/limited", "203.0.113.10:4000", nil)
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("zero-burst request = %d, want 429", rec.Code)
		}

		if retryAfter := rec.Header().Get(echo.HeaderRetryAfter); retryAfter != "" {
			t.Errorf("Retry-After = %q, want omitted when no reservation is possible", retryAfter)
		}
	})
}

func TestMiddleware_unlimitedLimiterFailsOpen(t *testing.T) {
	mw := newMiddleware(t, webratelimit.Options{
		Limiter: ratelimit.NewKeyed(0, 0, 100),
	})

	srv := newTestServer(t)
	srv.Echo().Use(mw.Handler())
	srv.Echo().GET("/open", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	for i := 0; i < 5; i++ {
		if rec := doRequest(srv, http.MethodGet, "/open", "203.0.113.10:4000", nil); rec.Code != http.StatusOK {
			t.Fatalf("request %d = %d, want 200 (unlimited limiter)", i, rec.Code)
		}
	}
}

func TestMiddleware_newDefaultsKeyByIPRejectsNilLimiterAndComputesRetryAfter(t *testing.T) {
	if _, err := webratelimit.New(webratelimit.Options{}); !errors.Is(err, webratelimit.ErrInvalidConfig) {
		t.Errorf("New(nil limiter) error = %v, want ErrInvalidConfig", err)
	}

	limiter := ratelimit.NewKeyed(2, 1, 100)
	mw := newMiddleware(t, webratelimit.Options{Limiter: limiter})

	opts := mw.Options()
	if opts.Limiter != limiter || opts.Key == nil {
		t.Fatalf("Options() = %+v, want same limiter and default Key", opts)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.10:4000"
	got, want := opts.Key(echo.NewContext(req, httptest.NewRecorder())), "203.0.113.10"
	if got != want {
		t.Errorf("default key = %q, want %q", got, want)
	}

	if limiterKey := "203.0.113.10"; !limiter.Allow(limiterKey) {
		t.Fatal("burst token unexpectedly unavailable")
	}

	rec := httptest.NewRecorder()
	c := echo.NewContext(req, rec)
	if err := mw.Handler()(func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})(c); !errors.Is(err, webratelimit.ErrRateLimited) {
		t.Fatalf("over-limit error = %v, want ErrRateLimited", err)
	}

	seconds, err := strconv.Atoi(rec.Header().Get(echo.HeaderRetryAfter))
	if err != nil || seconds < 1 {
		t.Errorf("Retry-After = %q (%v), want integer >= 1", rec.Header().Get(echo.HeaderRetryAfter), err)
	}
}
