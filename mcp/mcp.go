// Package mcp wraps mark3labs/mcp-go and exposes the Model Context
// Protocol as a hex transport (ADR-0021): hex/mcp owns the server and
// the streamable-HTTP plumbing; consumers define the tools and
// resources. It knows nothing about what the tools mean.
//
// This mirrors how hex/web wraps echo (the framework owns the server,
// the app defines routes) and how hex/ai wraps the LLM client. Register
// mcp/provider to bind a *Server under "mcp" and mount its handler on
// the hex/web server; or construct one directly and mount Handler() on
// any net/http mux.
//
// Tools come in two flavours: the untyped (*Server).Tool receives
// arguments as a map, while the package-level AddTool derives a typed
// input schema from a Go struct and binds arguments into it:
//
//	type SearchIn struct {
//	    Query string `json:"query" jsonschema:"required" jsonschema_description:"terms to search"`
//	}
//	mcp.AddTool(srv, "search_wiki", "Search the wiki", func(ctx context.Context, in SearchIn) (string, error) {
//	    …
//	})
package mcp

import (
	"context"
	"net/http"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/jordanbrauer/hex/build"
	hexlog "github.com/jordanbrauer/hex/log"
)

// Options configures a Server. The zero value yields a stateless server
// named "hex" on "/mcp" reporting the build version.
type Options struct {
	// Name is the server name reported to clients. Defaults to "hex".
	Name string

	// Version is the server version reported to clients. Defaults to
	// build.Version().
	Version string

	// Stateful disables stateless mode. By default every JSON-RPC
	// request is self-contained (no server-side session state), which
	// suits horizontally-scaled deployments.
	Stateful bool

	// Path is where a provider mounts the handler. Defaults to "/mcp".
	Path string

	// SniffClient enables attributing requests to clients by
	// User-Agent, logged at debug level. Opt-in.
	SniffClient bool
}

// Server is a hex-owned MCP server: transport and mounting come from
// here, tool meaning comes from the consumer.
type Server struct {
	opts Options
	mcp  *server.MCPServer
	http *server.StreamableHTTPServer
}

// New constructs a Server. Register tools and resources on it, then
// mount Handler (mcp/provider does both when wired into a hex.App).
func New(o Options) *Server {
	if o.Name == "" {
		o.Name = "hex"
	}

	if o.Version == "" {
		o.Version = build.Version()
	}

	if o.Path == "" {
		o.Path = "/mcp"
	}

	m := server.NewMCPServer(
		o.Name,
		o.Version,
		server.WithToolCapabilities(true),
		server.WithResourceCapabilities(true, false),
		server.WithRecovery(),
	)

	return &Server{
		opts: o,
		mcp:  m,
		http: server.NewStreamableHTTPServer(m, server.WithStateLess(!o.Stateful)),
	}
}

// ToolFunc handles one untyped tool call: arguments arrive as a decoded
// JSON object, and the returned string becomes the tool's text content.
// A returned error is reported to the client as a tool error.
type ToolFunc func(ctx context.Context, args map[string]any) (string, error)

// Tool registers a tool with an untyped argument map. Pass extra mcp-go
// tool options (property definitions, annotations) as needed; read-only
// tools should carry mcplib.WithReadOnlyHintAnnotation(true).
func (s *Server) Tool(name, description string, fn ToolFunc, opts ...mcplib.ToolOption) {
	opts = append([]mcplib.ToolOption{mcplib.WithDescription(description)}, opts...)

	s.mcp.AddTool(mcplib.NewTool(name, opts...), func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		out, err := fn(ctx, req.GetArguments())
		if err != nil {
			return mcplib.NewToolResultError(err.Error()), nil
		}

		return mcplib.NewToolResultText(out), nil
	})
}

// AddTool registers a tool with a typed input: the input schema is
// derived from I's jsonschema tags, and arguments bind into a fresh I
// per call. (Package-level because Go methods cannot be generic.)
func AddTool[I any](s *Server, name, description string, fn func(ctx context.Context, in I) (string, error)) {
	s.mcp.AddTool(
		mcplib.NewTool(name, mcplib.WithDescription(description), mcplib.WithInputSchema[I]()),
		func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
			var in I
			if err := req.BindArguments(&in); err != nil {
				return mcplib.NewToolResultError("invalid arguments: " + err.Error()), nil
			}

			out, err := fn(ctx, in)
			if err != nil {
				return mcplib.NewToolResultError(err.Error()), nil
			}

			return mcplib.NewToolResultText(out), nil
		},
	)
}

// ResourceFunc produces one resource's text content on read.
type ResourceFunc func(ctx context.Context) (string, error)

// Resource registers a static resource served at uri with the given
// MIME type.
func (s *Server) Resource(uri, name, mime string, fn ResourceFunc) {
	s.mcp.AddResource(
		mcplib.NewResource(uri, name, mcplib.WithMIMEType(mime)),
		func(ctx context.Context, req mcplib.ReadResourceRequest) ([]mcplib.ResourceContents, error) {
			text, err := fn(ctx)
			if err != nil {
				return nil, err
			}

			return []mcplib.ResourceContents{
				mcplib.TextResourceContents{URI: uri, MIMEType: mime, Text: text},
			}, nil
		},
	)
}

// Handler returns the streamable-HTTP handler, ready to mount on
// hex/web (mcp/provider does) or any net/http mux. When Options.
// SniffClient is set, requests are attributed to their client
// User-Agent at debug level.
func (s *Server) Handler() http.Handler {
	if !s.opts.SniffClient {
		return s.http
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hexlog.Debug("mcp request", "method", r.Method, "client", r.UserAgent())
		s.http.ServeHTTP(w, r)
	})
}

// Path returns the mount path a provider should serve Handler on.
func (s *Server) Path() string { return s.opts.Path }

// MCP returns the underlying mcp-go server — the escape hatch for
// capabilities the wrapper does not surface (prompts, resource
// templates, completions, hooks).
func (s *Server) MCP() *server.MCPServer { return s.mcp }
