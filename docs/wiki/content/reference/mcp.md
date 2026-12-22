---
title: MCP
summary: "Model Context Protocol as a hex transport: the server and its options, typed and untyped tools, static resources, streamable-HTTP mounting, provider config, client wiring, the site's four non-annotated tools, and the package-only model-action projection."
aliases: [hex/mcp, model context protocol, mcp server, mcp tools, mcp transport, streamable http]
tags: [reference, mcp]
verified_until: 2027-06-08
infobox:
  package: "`hex/mcp`"
  provider: "`hex/mcp/provider`"
  config: "`mcp.*` ([[Configuration]])"
  related: "[[AI]], [[HTTP server]], [[Site engine]], [[Providers]], [[Model MCP projection]]"
---

# MCP

`hex/mcp` wraps [mark3labs/mcp-go](https://github.com/mark3labs/mcp-go) and
exposes the Model Context Protocol as a hex transport (ADR-0021,
`docs/adr/0021-hex-mcp.md`). The package owns the server and the
streamable-HTTP plumbing; **consumers define the tools and resources**. It knows
nothing about what a tool means. Model actions can be registered as tools on
the same server through the package-only [[Model MCP projection]]
(`hex/model/mcp`) — no Huma, no bridge dependency, and no HTTP round trip.

This mirrors [[HTTP server|hex/web]] wrapping echo and [[AI|hex/ai]] wrapping an
LLM client: the framework owns the transport, the application owns the routes,
prompts, and tool behaviour. Register `hex/mcp/provider` to bind a `*mcp.Server`
under `"mcp"` and mount its handler on the hex/web server, or construct a server
directly and mount `Handler()` on any `net/http` mux.

## When to use it

- To expose an application's capabilities to MCP clients (editor agents, chat
  assistants, automation) over HTTP.
- To give a documentation site read-only search and page-fetch tools: `hex gen
  docs --serve --mcp` registers the [[Site engine|site's]] four tools for you.
- To script a tool surface from Lua or an AI agent: the transport stays the
  same, the tools stay yours.
- To mount the handler somewhere other than hex/web: any `net/http` mux works.

Do not use it as an RPC framework for your own services, and do not expect the
wrapper to model your domain. It is transport plus registration helpers; the
escape hatch `Server.MCP()` reaches the underlying mcp-go server for prompts,
resource templates, completions, and hooks.

## The mental model

```text
mcp.New(Options) ──► *mcp.Server
                       ├─ Tool(name, description, fn)      untyped map input
                       ├─ AddTool[I](srv, name, desc, fn)  typed struct input
                       ├─ Resource(uri, name, mime, fn)    static text
                       └─ Handler() ──► http.Handler ──► mounted at Path

hex/mcp/provider
  Register ──► build server from mcp.* config, bind "mcp"
  Boot     ──► mount GET/POST/DELETE <path> on the "http" web server
```

The handler is the standard streamable-HTTP transport. By default the server is
**stateless**: every JSON-RPC request is self-contained, with no server-side
session state, which suits horizontally scaled deployments. Setting
`Options.Stateful` (or `stateless = false` in config) turns sessions on.

## Options

| Option | Default | Meaning |
|---|---|---|
| `Name` | `"hex"` | Server name reported to clients. |
| `Version` | `build.Version()` | Server version reported to clients. |
| `Stateful` | `false` | Disable stateless mode; keep per-session state. |
| `Path` | `"/mcp"` | Where a provider mounts the handler. |
| `SniffClient` | `false` | Attribute requests to clients by `User-Agent`, logged at debug level. |

`mcp.New` enables tool and resource capabilities and installs recovery
middleware, so a panicking tool handler returns an error response instead of
taking the server down. The zero `Options` yields a stateless server named
`hex` on `/mcp` reporting the build version.

## Tools

Tools come in two flavours. The untyped form receives its arguments as a decoded
JSON object; the typed form derives a JSON schema from a Go struct and binds
arguments into a fresh value per call.

```go
package main

import (
	"context"
	"fmt"

	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/jordanbrauer/hex/mcp"
)

func registerTools(srv *mcp.Server) {
	// Untyped: arguments arrive as a map.
	srv.Tool("ping", "Reply with pong", func(ctx context.Context, args map[string]any) (string, error) {
		return "pong", nil
	}, mcplib.WithReadOnlyHintAnnotation(true))

	// Typed: the input struct is the schema.
	type SearchIn struct {
		Query string `json:"query" jsonschema_description:"search terms"`
		Limit int    `json:"limit,omitempty" jsonschema_description:"max results (default 10)"`
	}

	mcp.AddTool(srv, "search_wiki", "Search the documentation",
		func(ctx context.Context, in SearchIn) (string, error) {
			if in.Limit <= 0 {
				in.Limit = 10
			}

			return fmt.Sprintf("%d results for %q", in.Limit, in.Query), nil
		})
}

func main() {
	registerTools(mcp.New(mcp.Options{}))
}
```

`AddTool` is a package-level function because Go methods cannot be generic. Both
forms share the same result contract:

- The returned string becomes the tool's text content.
- A returned error is reported to the client as a **tool error** (`IsError`),
  not a transport failure. The model can see it and recover.
- A panic is recovered by the server and reported as an error response.

### Typed input rules

The input schema comes from the `encoding/json` and `jsonschema` tags on the
struct:

| Rule | Effect |
|---|---|
| A field without `,omitempty` in its `json` tag | Listed in the schema's `required` array. |
| `,omitempty` | Optional; omitted from `required`. |
| `jsonschema_description:"…"` | Property description (the form hex's own tools use). |
| `jsonschema:"description …"` | Also sets a property description. |
| `jsonschema:"enum=a,enum=b"` | Restricts a string field to the listed values. |

The schema is advisory on the binding path: a call that omits a required
property still reaches the handler, with that field at its zero value. Default
values in the handler are therefore not optional politeness — they are part of
the tool's contract.

For richer property definitions and annotations on an untyped tool, pass
mcp-go `ToolOption`s; read-only tools should carry
`mcplib.WithReadOnlyHintAnnotation(true)` so clients can surface that.

## Resources

`Resource(uri, name, mime, fn)` registers one **static** resource. Reading it
calls `fn` and returns its string with the given MIME type:

```go
package main

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/build"
	"github.com/jordanbrauer/hex/mcp"
)

func main() {
	srv := mcp.New(mcp.Options{})

	srv.Resource("hex://version", "version", "text/plain", func(ctx context.Context) (string, error) {
		return build.Version(), nil
	})

	fmt.Println(srv.Path())
}
```

Resource templates, subscriptions, and completions are not wrapped. Use
`Server.MCP()` when you need them.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(o Options) *Server` | Constructs the server; no listener is opened. |
| `Server.Tool` | `(name, description string, fn ToolFunc, opts ...mcplib.ToolOption)` | Untyped arguments. |
| `AddTool[I]` | `func AddTool[I any](s *Server, name, description string, fn func(context.Context, I) (string, error))` | Typed input schema and binding. |
| `Server.Resource` | `(uri, name, mime string, fn ResourceFunc)` | Static text resource. |
| `Server.Handler` | `func (s *Server) Handler() http.Handler` | Streamable-HTTP handler, optionally with client sniffing. |
| `Server.Path` | `func (s *Server) Path() string` | The configured mount path. |
| `Server.MCP` | `func (s *Server) MCP() *server.MCPServer` | Escape hatch to mcp-go. |
| `ToolFunc`, `ResourceFunc` | function types | Decoded arguments / resource content. |

`Handler()` is the only thing a serving layer needs. The provider wraps it with
`echo.WrapHandler` and registers `GET`, `POST`, and `DELETE` on the same path:
GET for SSE streams, POST for JSON-RPC, DELETE for session teardown. Registering
per method keeps `/mcp` from shadowing page routes.

## Provider and config

`hex/mcp/provider` reads the `mcp` namespace:

```toml
# config/mcp.toml
name = "hex"
path = "/mcp"
stateless = true
sniff_client = false
```

| Key | Default | Maps to |
|---|---|---|
| `name` | `"hex"` | `Options.Name`. |
| `path` | `"/mcp"` | `Options.Path`, and the mounted route. |
| `stateless` | `true` | `Options.Stateful` is its inverse. |
| `sniff_client` | `false` | `Options.SniffClient`. |

The provider's fields are `Namespace` (default `"mcp"`), `Binding` (default
`"mcp"`), and `HTTPBinding` (default `"http"`).

- **Register** resolves config, builds the server, and binds it as a singleton.
  Consumer providers resolve `"mcp"` in their own Register or Boot and add tools.
- **Boot** resolves the `"http"` web server and mounts the handler. Without
  `hex/web/provider` registered, Boot fails.
- There is no Shutdown work: the transport owns no resource that outlives the
  server.

Register `mcp/provider` before `site/provider` when you want the site's tools:
`site/provider` registers them in its Boot, and the CLI's site kernel registers
`config`, `search`, `mcp`, `site`, `web` in that order. A missing `"mcp"`
binding is a soft no-op for the site provider, so an app without MCP still
boots and serves pages.

## Client wiring

Any MCP client that speaks streamable HTTP can connect to
`http://<host>:<port><path>`. With the mcp-go client, the handshake is the
ordinary initialize, list, and call sequence:

```go
package main

import (
	"context"
	"fmt"
	"net/http/httptest"

	mcpclient "github.com/mark3labs/mcp-go/client"
	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/jordanbrauer/hex/mcp"
)

type searchIn struct {
	Query string `json:"query" jsonschema_description:"search terms"`
	Limit int    `json:"limit,omitempty" jsonschema_description:"max results"`
}

func main() {
	srv := mcp.New(mcp.Options{Name: "docs", Path: "/mcp"})

	mcp.AddTool(srv, "search_docs", "Search the documentation",
		func(ctx context.Context, in searchIn) (string, error) {
			if in.Limit <= 0 {
				in.Limit = 3
			}

			return fmt.Sprintf("%d results for %q", in.Limit, in.Query), nil
		})

	// A real deployment mounts srv.Handler() on hex/web instead.
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()

	client, err := mcpclient.NewStreamableHttpClient(httpSrv.URL)
	if err != nil {
		panic(err)
	}

	defer client.Close()

	initReq := mcplib.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcplib.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcplib.Implementation{Name: "example", Version: "0"}

	initRes, err := client.Initialize(context.Background(), initReq)
	if err != nil {
		panic(err)
	}

	fmt.Println("server:", initRes.ServerInfo.Name)

	call := mcplib.CallToolRequest{}
	call.Params.Name = "search_docs"
	call.Params.Arguments = map[string]any{"query": "hooks"}

	res, err := client.CallTool(context.Background(), call)
	if err != nil {
		panic(err)
	}

	fmt.Println(res.Content[0].(mcplib.TextContent).Text)
}
```

Over the wire, a stateless endpoint answers a JSON-RPC `initialize` request
directly; the response reports the configured server name and version.

## The site's MCP tools

When an MCP server is bound, `hex/site/provider` registers four tools in its
Boot. They only read the provider's current snapshot, but they are registered
without mcp-go annotations, so a client's `tools/list` does not report a
`readOnlyHint`. `hex gen docs --serve --mcp` turns the endpoint on for a
CLI-served site; without the flag the site opens no MCP endpoint.

| Tool | Arguments | Result |
|---|---|---|
| `search_wiki` | `query` (string), `limit` (int) | Fulltext hits with slugs, titles, summaries, tags, snippets, scores. |
| `get_entry` | `slug` (string) | Title, summary, plaintext, tags, outgoing links, backlink count, TOC. |
| `list_sections` | none | Sections with prefixes and entry counts. |
| `list_tags` | none | Every tag with its page count. |

Every tool resolves the provider's **current snapshot** per call, so a content
reload changes what MCP clients see without re-registering tools. An unknown
slug is a tool error. Results are compact JSON strings, which keeps them
readable by both humans and models. The endpoint path and statelessness come
from the `mcp` namespace, so `--mcp` needs no extra flags.

## Model action tools

`hex/model/mcp` (package `modelmcp`) is the package-only projection of model
actions onto an existing `*mcp.Server` (ADR-0031). Applications resolve the
`*model.Catalog` and `*mcp.Server` from the container in their own provider's
Boot, construct `modelmcp.New(catalog, modelmcp.Options{...})`, and call
`Adapter.Mount(server)`.

- Each selected model action registers as a tool named `<model>_<action>` in
  snake_case (`widget_store`, `widget_show`, `widget_publish`), or a name from
  `Options.ToolNames`.
- Descriptions and input schemas derive from cached model/action metadata plus
  `httpx` and `validate` tags — never generic `json`/`yaml`/`toml` tags. `index`
  takes `limit`/`offset`, `filters`, `sorts`, and `include`; `show` takes the
  primary field under its `httpx` name plus `include`, `destroy` takes the
  primary field only, `store`/`update` expose writable visible fields, and
  custom struct inputs flatten visible `httpx` fields into one JSON object.
- Handlers bind arguments into the action's typed input and call the shared
  `model.Dispatcher` directly. Validation, policy, hooks, transactions, and
  typed errors stay in model core; failures return structured MCP tool errors
  (`IsError: true`) whose `structuredContent` and JSON text fallback carry the
  canonical envelope (`code`/`kind`/`message`/`fields`/public `attrs`/`details`/
  `retryable`) plus `model`/`action` context, not transport failures or raw Go
  error strings.
- Read-only actions carry read-only annotations and `destroy` carries the
  destructive annotation. Hidden (`httpx:"-"`), readonly, transient, and
  relation fields stay out of writable schemas and results.
- Existing custom and site tools/resources on the same server remain untouched;
  mounting refuses to replace an existing tool name and is atomic after name
  checks.

See [[Model MCP projection]] for options, schema rules, and wiring examples.

## Failure modes

| Situation | Result |
|---|---|
| Resolve `"mcp"` without the provider | `container: binding "mcp" not found` |
| Provider Boot without `"http"` | `mcp/provider: resolve "http" (register web/provider first): …` |
| Unknown config namespace key | ignored by mapstructure; the default applies |
| Typed tool with malformed jsonschema tags | schema inference reports a warning and the tool's schema is incomplete; fix the tag |
| Tool handler returns an error | tool error result, `isError: true` |
| Model tool name collides with an existing tool | Model adapter mount fails before adding its tools |
| Tool handler panics | recovered and reported as an error result |
| Model tool arguments fail to bind | structured `invalid_argument` tool error with `invalid arguments: …` and model/action context |
| A required property is omitted | the handler runs with the field's zero value |

## Threading and ownership

- A `*Server` is safe to use from multiple goroutines: mcp-go serializes its
  own registries and sessions, and a stateless handler keeps no request state.
- Register tools and resources **before** the server starts serving. Mutating a
  tool set while requests are in flight is not part of the wrapper's contract.
- `Handler()` builds the handler for the configured server; call it once and
  mount the result, rather than rebuilding it per request.
- `Options.Stateful` shifts session ownership to the server: clients must keep
  their session ID and send it on subsequent requests. Stateless mode is the
  default because it needs no affinity.
- Tool functions run on the request goroutine. A slow tool blocks its own call,
  not the server; bound the work with a context timeout if it can hang.

## References

- GoDoc: [`hex/mcp`](https://pkg.go.dev/github.com/jordanbrauer/hex/mcp),
  [`hex/mcp/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/mcp/provider)
- ADR-0021 (`docs/adr/0021-hex-mcp.md`) — the transport and provider decision.
- Upstream: [mark3labs/mcp-go](https://github.com/mark3labs/mcp-go),
  [Model Context Protocol](https://modelcontextprotocol.io/)
- Tests: `mcp/mcp_test.go`, `mcp/provider/provider_test.go`
- Related: [[AI]], [[HTTP server]], [[Site engine]], [[Configuration]],
  [[Providers]], [[Model MCP projection]]
