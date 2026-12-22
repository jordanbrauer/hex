package openai_test

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"charm.land/fantasy"

	"github.com/jordanbrauer/hex/ai"
	"github.com/jordanbrauer/hex/ai/openai"
	aiprovider "github.com/jordanbrauer/hex/ai/provider"
	"github.com/jordanbrauer/hex/config"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/hextest"
)

//go:embed testdata
var testdataFS embed.FS

func loadStore(t *testing.T, scenario string, replacements ...string) *config.Store {
	t.Helper()

	data, err := fs.ReadFile(testdataFS, "testdata/"+scenario+"/ai.toml")
	if err != nil {
		t.Fatalf("read fixture %s: %v", scenario, err)
	}

	for i := 0; i+1 < len(replacements); i += 2 {
		data = bytes.ReplaceAll(data, []byte(replacements[i]), []byte(replacements[i+1]))
	}

	store, err := config.Load(config.Config{
		Sources: []fs.FS{fstest.MapFS{
			"ai.toml": &fstest.MapFile{Data: data},
		}},
	})
	if err != nil {
		t.Fatalf("config.Load(%s): %v", scenario, err)
	}

	return store
}

type providerCall struct {
	method string
	path   string
	header http.Header
}

func openAIServer(t *testing.T) (*httptest.Server, <-chan providerCall) {
	t.Helper()

	calls := make(chan providerCall, 1)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls <- providerCall{
			method: r.Method,
			path:   r.URL.Path,
			header: r.Header.Clone(),
		}

		w.Header().Set("Content-Type", "application/json")

		resp := map[string]any{
			"id":      "chatcmpl-test",
			"object":  "chat.completion",
			"created": 1711115037,
			"model":   "gpt-4o-mini",
			"choices": []any{map[string]any{
				"index": 0,
				"message": map[string]any{
					"role":    "assistant",
					"content": "ok",
				},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{
				"prompt_tokens":     4,
				"total_tokens":      34,
				"completion_tokens": 30,
			},
		}

		_ = json.NewEncoder(w).Encode(resp)
	}))

	t.Cleanup(server.Close)

	return server, calls
}

func TestFactory_requiresAPIKey(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")

	p, err := openai.Factory(context.Background(), loadStore(t, "keyless"))
	if err == nil {
		t.Fatal("Factory without API key returned nil error")
	}

	if p != nil {
		t.Errorf("Factory provider = %v, want nil", p)
	}

	if !strings.Contains(err.Error(), "api_key missing") {
		t.Errorf("Factory error = %v, want api_key missing message", err)
	}
}

func TestFactory_fallsBackToEnvironmentKey(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "env-openai-key")

	p, err := openai.Factory(context.Background(), loadStore(t, "keyless"))
	if err != nil {
		t.Fatalf("Factory: %v", err)
	}

	if p == nil {
		t.Fatal("Factory returned nil provider")
	}

	if got := p.Name(); got != openai.Name {
		t.Errorf("Name() = %q, want %q", got, openai.Name)
	}
}

func TestFactory_wiresConfigIntoHTTPRequests(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "env-should-lose")

	server, calls := openAIServer(t)
	store := loadStore(t, "configured", "__BASE_URL__", server.URL)

	p, err := openai.Factory(context.Background(), store)
	if err != nil {
		t.Fatalf("Factory: %v", err)
	}

	if got := p.Name(); got != openai.Name {
		t.Fatalf("Name() = %q, want %q", got, openai.Name)
	}

	model, err := p.LanguageModel(context.Background(), "gpt-4o-mini")
	if err != nil {
		t.Fatalf("LanguageModel: %v", err)
	}

	_, err = model.Generate(context.Background(), fantasy.Call{
		Prompt: fantasy.Prompt{{
			Role:    fantasy.MessageRoleUser,
			Content: []fantasy.MessagePart{fantasy.TextPart{Text: "hello"}},
		}},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	var call providerCall
	select {
	case call = <-calls:
	case <-time.After(2 * time.Second):
		t.Fatal("test server received no request")
	}

	if call.method != http.MethodPost {
		t.Errorf("method = %q, want POST", call.method)
	}

	if call.path != "/chat/completions" {
		t.Errorf("path = %q, want /chat/completions", call.path)
	}

	if got := call.header.Get("Authorization"); got != "Bearer config-openai-key" {
		t.Errorf("Authorization = %q, want configured key", got)
	}

	if got := call.header.Get("OpenAi-Organization"); got != "org-config" {
		t.Errorf("OpenAi-Organization = %q, want org-config", got)
	}

	if got := call.header.Get("OpenAi-Project"); got != "project-config" {
		t.Errorf("OpenAi-Project = %q, want project-config", got)
	}
}

func TestFactory_registersWithAIProvider(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")

	source, err := fs.Sub(testdataFS, "testdata/registration")
	if err != nil {
		t.Fatalf("fs.Sub(registration): %v", err)
	}

	app := hextest.NewApp(t,
		&configprovider.Provider{
			Sources: []fs.FS{aiprovider.Configs(), source},
		},
		&aiprovider.Provider{
			Factories: map[string]aiprovider.Factory{
				"openai": openai.Factory,
			},
		},
	)

	p, err := container.Make[fantasy.Provider](app, "ai.provider")
	if err != nil {
		t.Fatalf("Make(ai.provider): %v", err)
	}

	if got := p.Name(); got != openai.Name {
		t.Errorf("registered provider Name() = %q, want %q", got, openai.Name)
	}

	if ai.Default() == nil {
		t.Error("ai.Default() is nil after registration")
	}
}
