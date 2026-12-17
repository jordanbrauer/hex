package webtest_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jordanbrauer/hex/webtest"
)

func TestNewURL_externalServerPreservesClientSurface(t *testing.T) {
	mux := http.NewServeMux()

	mux.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Token") != "abc" {
			http.Error(w, "missing token", http.StatusUnauthorized)

			return
		}

		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!DOCTYPE html><html><body><h1>Hello</h1><div class="user-card">Alice</div></body></html>`)
	})

	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "session=abc123; Path=/")
		_, _ = fmt.Fprint(w, "signed in")
	})

	mux.HandleFunc("/whoami", func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session")
		if err != nil || cookie.Value != "abc123" || r.Header.Get("X-Token") != "abc" {
			http.Error(w, "missing session", http.StatusUnauthorized)

			return
		}

		_, _ = fmt.Fprint(w, "token=abc cookie=abc123")
	})

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	client := webtest.NewURL(t, ts.URL+"/")

	if got := client.URL(); got != ts.URL {
		t.Errorf("URL() = %q, want %q", got, ts.URL)
	}

	client.Header("X-Token", "abc").
		Get("hello").
		StatusIs(http.StatusOK).
		See("Hello").
		Find("h1").HasText("Hello")

	client.Get("/login").StatusIs(http.StatusOK).See("signed in")
	client.Get("/whoami").StatusIs(http.StatusOK).See("token=abc").See("cookie=abc123")
}

func TestNewURL_normalisesPathJoiningAndQueries(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-URI", r.URL.RequestURI())
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(ts.Close)

	client := webtest.NewURL(t, ts.URL+"/base/")

	if got := client.URL(); got != ts.URL+"/base" {
		t.Errorf("URL() = %q, want %q", got, ts.URL+"/base")
	}

	client.Get("page").StatusIs(http.StatusOK).HeaderIs("X-Request-URI", "/base/page")
	client.Get("/root").StatusIs(http.StatusOK).HeaderIs("X-Request-URI", "/base/root")
	client.Get("?q=1").StatusIs(http.StatusOK).HeaderIs("X-Request-URI", "/base?q=1")
	client.Get(ts.URL+"/absolute").StatusIs(http.StatusOK).HeaderIs("X-Request-URI", "/absolute")
}
