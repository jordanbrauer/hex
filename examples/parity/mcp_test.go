package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	mcpclient "github.com/mark3labs/mcp-go/client"
	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/jordanbrauer/hex/webtest"
)

func TestMCP_modelToolsOverHTTP(t *testing.T) {
	kernel := bootApp(t)
	seedApp(t, kernel)

	client := webtest.New(t, kernel)
	mcpClient, err := mcpclient.NewStreamableHttpClient(client.URL() + "/mcp")
	if err != nil {
		t.Fatalf("mcp client: %v", err)
	}

	t.Cleanup(func() { _ = mcpClient.Close() })

	initReq := mcplib.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcplib.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcplib.Implementation{Name: "parity-test", Version: "1"}

	if _, err := mcpClient.Initialize(context.Background(), initReq); err != nil {
		t.Fatalf("initialize: %v", err)
	}

	listReq := mcplib.ListToolsRequest{}
	tools, err := mcpClient.ListTools(context.Background(), listReq)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}

	names := make(map[string]bool, len(tools.Tools))
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}

	for _, want := range []string{
		"project_index", "project_show", "project_store", "project_update", "project_destroy",
		"task_index", "task_show", "task_store", "task_update", "task_destroy",
	} {
		if !names[want] {
			t.Errorf("missing tool %s in %v", want, names)
		}
	}

	callTool := func(name string, args map[string]any) *mcplib.CallToolResult {
		t.Helper()

		req := mcplib.CallToolRequest{}
		req.Params.Name = name
		req.Params.Arguments = args

		res, err := mcpClient.CallTool(context.Background(), req)
		if err != nil {
			t.Fatalf("call %s: %v", name, err)
		}

		return res
	}

	text := func(res *mcplib.CallToolResult) string {
		t.Helper()

		if len(res.Content) == 0 {
			t.Fatal("tool result has no content")
		}

		content, ok := res.Content[0].(mcplib.TextContent)
		if !ok {
			t.Fatalf("content = %T, want TextContent", res.Content[0])
		}

		return content.Text
	}

	stored := callTool("project_store", map[string]any{
		"id":          "mcp1",
		"name":        "MCP Project",
		"status":      "active",
		"description": "created over mcp",
	})
	if stored.IsError {
		t.Fatalf("project_store error: %s", text(stored))
	}

	var storedProject map[string]any
	if err := json.Unmarshal([]byte(text(stored)), &storedProject); err != nil {
		t.Fatalf("decode stored project: %v\n%s", err, text(stored))
	}

	if storedProject["id"] != "mcp1" || storedProject["name"] != "MCP Project" {
		t.Errorf("stored project = %v", storedProject)
	}

	shown := callTool("project_show", map[string]any{"id": "mcp1"})
	if shown.IsError {
		t.Fatalf("project_show error: %s", text(shown))
	}

	if !strings.Contains(text(shown), "MCP Project") {
		t.Errorf("project_show = %s", text(shown))
	}

	indexed := callTool("project_index", map[string]any{"limit": 10, "offset": 0})
	if indexed.IsError {
		t.Fatalf("project_index error: %s", text(indexed))
	}

	if !strings.Contains(text(indexed), "mcp1") {
		t.Errorf("project_index missing created project: %s", text(indexed))
	}

	task := callTool("task_store", map[string]any{
		"id":         "mcpt1",
		"project_id": "mcp1",
		"title":      "MCP Task",
		"status":     "open",
		"priority":   3,
	})
	if task.IsError {
		t.Fatalf("task_store error: %s", text(task))
	}

	invalid := callTool("project_store", map[string]any{
		"id":     "bad",
		"name":   "",
		"status": "nope",
	})
	if !invalid.IsError {
		t.Fatalf("invalid project_store = %s, want tool error", text(invalid))
	}

	if !strings.Contains(text(invalid), "validation") {
		t.Errorf("validation tool error = %s", text(invalid))
	}
}
