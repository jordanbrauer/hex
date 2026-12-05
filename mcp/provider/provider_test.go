package provider_test

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/mcp"
	"github.com/jordanbrauer/hex/mcp/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"
)

// stubWeb binds an unstarted *web.Server as "http", standing in for
// web/provider (which would open a real port on Boot).
type stubWeb struct {
	hexprovider.Base

	server *web.Server
}

func (p *stubWeb) Register(app hexprovider.Application) error {
	p.server = web.New(web.Options{})

	app.Singleton("http", func(*container.Container) (any, error) {
		return p.server, nil
	})

	return nil
}

func TestProvider_bindsServerAndMountsItOnWeb(t *testing.T) {
	kernel := hex.New()
	stub := &stubWeb{}

	err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{provider.Configs()}},
		stub,
		&provider.Provider{},
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	srv, err := container.Make[*mcp.Server](kernel, "mcp")
	if err != nil {
		t.Fatalf("Make(mcp): %v", err)
	}

	srv.Tool("ping", "Replies with pong", func(ctx context.Context, args map[string]any) (string, error) {
		return "pong", nil
	})

	// A JSON-RPC initialize POSTed to the mounted path must reach the
	// MCP server (a 404 would mean the Boot mounting never happened).
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`

	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	rec := httptest.NewRecorder()
	stub.server.Echo().ServeHTTP(rec, req)

	if rec.Code == http.StatusNotFound {
		t.Fatalf("POST /mcp = 404 — handler not mounted")
	}

	if !strings.Contains(rec.Body.String(), "protocolVersion") && !strings.Contains(rec.Body.String(), "serverInfo") {
		t.Errorf("initialize response = %.120q, want an MCP result", rec.Body.String())
	}
}

func TestProvider_missingWebBindingFailsTheBoot(t *testing.T) {
	kernel := hex.New()

	err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{provider.Configs()}},
		&provider.Provider{},
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err == nil ||
		!strings.Contains(err.Error(), `"http"`) {
		t.Fatalf("Bootstrap without web = %v, want an error naming the missing http binding", err)
	}
}
