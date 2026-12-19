package view_test

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/view"
)

//go:embed testdata-requestfunc
var requestFuncTemplates embed.FS

func TestWithRequestFuncs_isolatesPerRenderContextAndKeepsRendering(t *testing.T) {
	fsys, err := fs.Sub(requestFuncTemplates, "testdata-requestfunc")
	if err != nil {
		t.Fatalf("sub requestfunc testdata: %v", err)
	}

	engine, err := view.New(fsys, view.WithRequestFuncs(func(c *echo.Context) template.FuncMap {
		return template.FuncMap{
			"requestValue": func() string {
				if c == nil {
					return "nil"
				}

				return c.QueryParam("v")
			},
		}
	}))
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	e := echo.New()
	e.GET("/", func(c *echo.Context) error {
		var out bytes.Buffer
		if err := engine.Render(c, &out, "page", nil); err != nil {
			return err
		}

		return c.String(http.StatusOK, out.String())
	})

	for _, value := range []string{"alpha", "beta", "alpha"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/?v="+value, nil)
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET v=%s = %d: %s", value, rec.Code, rec.Body.String())
		}

		want := "value=" + value + ";partial=frag=" + value
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET v=%s output = %q, want containing %q", value, rec.Body.String(), want)
		}
	}

	var partial bytes.Buffer
	if err := engine.Partial(&partial, "fragment", nil); err != nil {
		t.Fatalf("Partial after Render: %v", err)
	}

	if strings.TrimSpace(partial.String()) != "frag=nil" {
		t.Errorf("Partial output = %q, want nil-context fallback", partial.String())
	}
}

func TestWithRequestFuncs_concurrentRendersStayIsolated(t *testing.T) {
	fsys, err := fs.Sub(requestFuncTemplates, "testdata-requestfunc")
	if err != nil {
		t.Fatalf("sub requestfunc testdata: %v", err)
	}

	engine, err := view.New(fsys, view.WithRequestFuncs(func(c *echo.Context) template.FuncMap {
		return template.FuncMap{
			"requestValue": func() string {
				if c == nil {
					return "nil"
				}

				return c.QueryParam("v")
			},
		}
	}))
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	e := echo.New()
	e.GET("/", func(c *echo.Context) error {
		var out bytes.Buffer
		if err := engine.Render(c, &out, "page", nil); err != nil {
			return err
		}

		return c.String(http.StatusOK, out.String())
	})

	var wg sync.WaitGroup

	for i := range 24 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			value := "v" + strconv.Itoa(i)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?v="+value, nil))

			if rec.Code != http.StatusOK {
				t.Errorf("GET v=%s = %d: %s", value, rec.Code, rec.Body.String())

				return
			}

			want := "value=" + value + ";partial=frag=" + value
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("GET v=%s output = %q, want %q", value, rec.Body.String(), want)
			}
		}()
	}

	wg.Wait()
}
