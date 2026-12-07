package mcp_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	mcpclient "github.com/mark3labs/mcp-go/client"
	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/jordanbrauer/hex/mcp"
)

// connect starts the server's handler on a test HTTP server and returns
// an initialized MCP client speaking streamable HTTP to it, plus the
// server's initialize result.
func connect(t *testing.T, srv *mcp.Server) (*mcpclient.Client, *mcplib.InitializeResult) {
	t.Helper()

	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	c, err := mcpclient.NewStreamableHttpClient(httpSrv.URL)
	if err != nil {
		t.Fatalf("client: %v", err)
	}

	t.Cleanup(func() { _ = c.Close() })

	initReq := mcplib.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcplib.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcplib.Implementation{Name: "test", Version: "0"}

	initRes, err := c.Initialize(context.Background(), initReq)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	return c, initRes
}

func TestServer_defaultsReportedToClients(t *testing.T) {
	srv := mcp.New(mcp.Options{})
	_, initRes := connect(t, srv)

	if got := initRes.ServerInfo.Name; got != "hex" {
		t.Errorf("server name = %q, want default hex", got)
	}

	if srv.Path() != "/mcp" {
		t.Errorf("Path() = %q, want /mcp", srv.Path())
	}
}

func TestTool_untypedRegistrationListsAndCalls(t *testing.T) {
	srv := mcp.New(mcp.Options{})
	srv.Tool("ping", "Replies with pong", func(ctx context.Context, args map[string]any) (string, error) {
		return "pong", nil
	}, mcplib.WithReadOnlyHintAnnotation(true))

	c, _ := connect(t, srv)

	tools, err := c.ListTools(context.Background(), mcplib.ListToolsRequest{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}

	if len(tools.Tools) != 1 || tools.Tools[0].Name != "ping" {
		t.Fatalf("tools = %+v, want [ping]", tools.Tools)
	}

	if tools.Tools[0].Annotations.ReadOnlyHint == nil || !*tools.Tools[0].Annotations.ReadOnlyHint {
		t.Error("readOnlyHint annotation not carried through")
	}

	res, err := c.CallTool(context.Background(), mcplib.CallToolRequest{
		Params: mcplib.CallToolParams{Name: "ping"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}

	if text := resultText(t, res); text != "pong" {
		t.Errorf("result = %q, want pong", text)
	}
}

type echoIn struct {
	Message string `json:"message" jsonschema:"required" jsonschema_description:"Text to echo back"`
	Times   int    `json:"times" jsonschema_description:"Repetitions (default 1)"`
}

func TestAddTool_typedInputBindsAndValidates(t *testing.T) {
	srv := mcp.New(mcp.Options{})

	mcp.AddTool(srv, "echo", "Echo a message", func(ctx context.Context, in echoIn) (string, error) {
		if in.Times < 1 {
			in.Times = 1
		}

		return strings.Repeat(in.Message, in.Times), nil
	})

	c, _ := connect(t, srv)

	// The schema derived from echoIn must reach clients.
	tools, err := c.ListTools(context.Background(), mcplib.ListToolsRequest{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}

	props, _ := tools.Tools[0].InputSchema.Properties["message"].(map[string]any)
	if props["type"] != "string" {
		t.Errorf("derived schema message property = %v, want type string", props)
	}

	call := mcplib.CallToolRequest{}
	call.Params.Name = "echo"
	call.Params.Arguments = map[string]any{"message": "hi", "times": 3}

	res, err := c.CallTool(context.Background(), call)
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}

	if text := resultText(t, res); text != "hihihi" {
		t.Errorf("result = %q, want hihihi", text)
	}
}

func TestTool_handlerErrorsBecomeToolErrors(t *testing.T) {
	srv := mcp.New(mcp.Options{})
	srv.Tool("fail", "Always fails", func(ctx context.Context, args map[string]any) (string, error) {
		return "", fmt.Errorf("database is down")
	})

	c, _ := connect(t, srv)

	res, err := c.CallTool(context.Background(), mcplib.CallToolRequest{
		Params: mcplib.CallToolParams{Name: "fail"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err) // transport-level success
	}

	if !res.IsError {
		t.Error("IsError = false, want tool error result")
	}

	if text := resultText(t, res); !strings.Contains(text, "database is down") {
		t.Errorf("error text = %q, want the handler's message", text)
	}
}

func TestResource_servedAtURI(t *testing.T) {
	srv := mcp.New(mcp.Options{})
	srv.Resource("hex://about", "about", "text/plain", func(ctx context.Context) (string, error) {
		return "hex framework", nil
	})

	c, _ := connect(t, srv)

	res, err := c.ReadResource(context.Background(), mcplib.ReadResourceRequest{
		Params: mcplib.ReadResourceParams{URI: "hex://about"},
	})
	if err != nil {
		t.Fatalf("ReadResource: %v", err)
	}

	contents, ok := res.Contents[0].(mcplib.TextResourceContents)
	if !ok || contents.Text != "hex framework" || contents.MIMEType != "text/plain" {
		t.Errorf("contents = %+v, want text/plain 'hex framework'", res.Contents)
	}
}

func resultText(t *testing.T, res *mcplib.CallToolResult) string {
	t.Helper()

	if len(res.Content) == 0 {
		t.Fatal("result has no content")
	}

	text, ok := res.Content[0].(mcplib.TextContent)
	if !ok {
		t.Fatalf("content = %T, want TextContent", res.Content[0])
	}

	return text.Text
}
