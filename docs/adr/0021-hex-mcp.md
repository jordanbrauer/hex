# ADR 0021 — hex/mcp: MCP transport + provider

- **Status:** Accepted
- **Provenance:** drafted in the `wiki` repo's engine plan; moved here on acceptance (Track-1 plan material now lives only in this repo). Plan docs live in `.backlog/docs/zine/`.
- **Package:** `github.com/jordanbrauer/hex/mcp`
- **Related:** `hex/ai` (LLM wrapper), `hex/web` (HTTP transport)

## Decision

We added a top-level `hex/mcp` package that wraps
`github.com/mark3labs/mcp-go` and provides a service provider which binds an
MCP server into the container and mounts its **streamable-HTTP** handler on the
`hex/web` echo server. `hex/mcp` is transport-only: it knows nothing about
wikis, docs, or tools' meaning. Consumers register their own tools and
resources.

This mirrors how `hex/web` wraps echo (the framework owns the server; the app
defines routes) and how `hex/ai` wraps the LLM client (the framework owns the
provider; the app writes prompts).

### Server

```go
package mcp

type Options struct {
	Name      string        // server name reported to clients
	Version   string        // default: build version
	StateLess bool          // default true (self-contained JSON-RPC per request)
	Path      string        // default "/mcp"
	SniffClient bool        // opt-in: attribute calls by User-Agent
}

type Server struct { /* wraps *mcplib.MCPServer */ }

func New(o Options) *Server

// Typed registration helpers over mcp-go's primitive API.
func (s *Server) Tool(name, description string, input any, fn ToolFunc)
func (s *Server) Resource(uri, name, mime string, fn ResourceFunc)

// Streamable-HTTP handler for mounting on hex/web (or any net/http mux).
func (s *Server) Handler() http.Handler

// Escape hatch to the underlying mcp-go server.
func (s *Server) MCP() *mcplib.MCPServer
```

### Provider

`mcp/provider.Provider{Namespace: "mcp", Path: "/mcp"}`:

- **Register** — bind the `*Server` under `"mcp"`; consumers resolve it in their
  own providers/routes to register tools.
- **Boot** — resolve `"http"` from the container and mount `server.Handler()` at
  `Path` on the echo instance (explicit `GET/POST/DELETE` method routes, so the
  Go 1.22 mux doesn't reject `/mcp` as more general than page routes).
- Publishes embedded config (`mcp.toml` + `mcp.cue`) via `Configs() fs.FS`.

## Context

The `wiki` prototype already used `mcp-go` directly in
`internal/infra/mcp/server.go` — five read-only tools plus one static resource
per entry. That code is small but entirely reusable, and MCP is not a
docs-specific concern: any hex app exposing tools to LLM clients (agents,
`hex/ai` pipelines, `hex/tui` REPLs) wants it. With `hex/ai` already in the
framework, an MCP transport package fills the obvious gap between "a hex app
can call an LLM" and "an LLM client can call a hex app."

MCP is transport, not opinion — so it belongs upstream, exactly like `hex/web`.
The docs engine defines `search_wiki`, `get_entry`, etc.; `hex/mcp` just gets
those onto the wire.

Two details carried over from the prototype:

- **Stateless streamable HTTP** (`WithStateLess(true)`) — every JSON-RPC request
  is self-contained; no server-side session state. Routes registered per method.
- **Optional client-identity sniffing** — the prototype wanted to attribute MCP
  calls by `User-Agent`. This lands as an opt-in `Server` option/middleware in
  `hex/mcp` (not `hex/web`), since it is MCP-specific.

## Consequences

- The engine's `internal/infra/mcp` collapses to "define tools + resources";
  transport and mounting come from `hex/mcp`.
- New dependency `mark3labs/mcp-go` joins the framework's wrapped libraries;
  record it in the wrapped-libraries table.
- Compression correctness matters: MCP `GET /mcp` is a streaming (SSE) endpoint,
  so `hex/web`'s compression middleware must pass `Flush` through (see ADR
  0018). `hex/mcp` relies on that.
- Read-only tools should carry `readOnlyHint` annotations; the `Tool` helper
  accepts annotations so the engine sets them.
