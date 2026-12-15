package lua_test

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/yuin/goldmark"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/export"
	"github.com/jordanbrauer/hex/site/lua"
	"github.com/jordanbrauer/hex/view"
)

//go:embed testdata
var testdataFS embed.FS

func sub(t *testing.T, dir string) fs.FS {
	t.Helper()

	s, err := fs.Sub(testdataFS, "testdata/"+dir)
	if err != nil {
		t.Fatalf("sub %s: %v", dir, err)
	}

	return s
}

// buildSite renders the fixture content with the blocks extension attached.
func buildSite(t *testing.T, blocks *lua.Blocks) (*site.Site, error) {
	t.Helper()

	return site.Build(context.Background(), site.Options{
		Source:     sub(t, "content"),
		Extensions: []goldmark.Extender{blocks.Extension()},
	})
}

// installModule installs the site module against env for the given bindings.
func installModule(t *testing.T, env *hexlua.Environment, b lua.Bindings) {
	t.Helper()

	if err := lua.New(b).Install(env); err != nil {
		t.Fatalf("install site module: %v", err)
	}
}

// luaBlocks loads the fixture Lua scripts into a fresh environment.
func luaBlocks(t *testing.T) (*lua.Blocks, *hexlua.Environment) {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	blocks := lua.NewBlocks()
	installModule(t, env, lua.Bindings{Blocks: blocks})

	if err := lua.LoadFS(env, sub(t, "scripts")); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}

	return blocks, env
}

func TestBlocks_luaHandlersRenderIntoPages(t *testing.T) {
	blocks, _ := luaBlocks(t)

	if got := blocks.Names(); len(got) != 2 || got[0] != "badge" || got[1] != "greeting" {
		t.Fatalf("Names() = %v, want [badge greeting]", got)
	}

	site, err := buildSite(t, blocks)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	defer func() { _ = site.Close() }()

	html := string(site.Entry("/index").HTML)

	if !strings.Contains(html, `<p class="greeting">Hello, World!</p>`) {
		t.Errorf("greeting block did not render with args: %.300q", html)
	}

	if !strings.Contains(html, `<span class="badge">beta</span>`) {
		t.Errorf("badge block did not render its body: %.300q", html)
	}

	// The raw block syntax must not leak into the output.
	if strings.Contains(html, ":::") {
		t.Errorf("block fence leaked into HTML: %.300q", html)
	}
}

func TestBlocks_goHandlersWorkToo(t *testing.T) {
	blocks := lua.NewBlocks()
	blocks.Register("greeting", func(ctx lua.BlockContext) (string, error) {
		return "<strong>" + ctx.Name + ":" + ctx.Args + "</strong>", nil
	})
	blocks.Register("badge", func(ctx lua.BlockContext) (string, error) {
		return "<em>" + strings.TrimSpace(ctx.Body) + "</em>", nil
	})

	site, err := buildSite(t, blocks)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	defer func() { _ = site.Close() }()

	html := string(site.Entry("/index").HTML)

	if !strings.Contains(html, "<strong>greeting:World</strong>") {
		t.Errorf("go handler output missing: %.300q", html)
	}

	if !strings.Contains(html, "<em>beta</em>") {
		t.Errorf("go handler body missing: %.300q", html)
	}
}

func TestBlocks_unknownBlockFailsTheBuild(t *testing.T) {
	_, err := buildSite(t, lua.NewBlocks())
	if err == nil || !strings.Contains(err.Error(), `no handler registered for block "greeting"`) {
		t.Fatalf("Build without handlers = %v, want unknown-block error", err)
	}
}

func TestBlocks_handlerErrorsFailTheBuild(t *testing.T) {
	blocks := lua.NewBlocks()
	blocks.Register("greeting", func(lua.BlockContext) (string, error) {
		return "", errors.New("kaboom")
	})
	blocks.Register("badge", func(lua.BlockContext) (string, error) { return "", nil })

	_, err := buildSite(t, blocks)
	if err == nil || !strings.Contains(err.Error(), "kaboom") {
		t.Fatalf("Build with failing handler = %v, want the handler error", err)
	}
}

func TestLoadFS_namesScriptErrors(t *testing.T) {
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	blocks := lua.NewBlocks()
	installModule(t, env, lua.Bindings{Blocks: blocks})

	bad := fstest.MapFS{"broken.lua": {Data: []byte("this is not lua(")}}

	err := lua.LoadFS(env, bad)
	if err == nil || !strings.Contains(err.Error(), "broken.lua") {
		t.Fatalf("LoadFS on invalid script = %v, want error naming the file", err)
	}
}

func TestInstall_requiresSiteModuleViaRequire(t *testing.T) {
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	blocks := lua.NewBlocks()
	installModule(t, env, lua.Bindings{Blocks: blocks})

	err := env.ExecString(`
		local site = require("site")
		site.block("shout", function(ctx) return string.upper(ctx.args) end)
	`, "inline.lua")
	if err != nil {
		t.Fatalf("ExecString: %v", err)
	}

	fn, ok := blocks.Handler("shout")
	if !ok {
		t.Fatal("handler not registered from Lua")
	}

	out, err := fn(lua.BlockContext{Args: "loud"})
	if err != nil {
		t.Fatalf("handler: %v", err)
	}

	if out != "LOUD" {
		t.Errorf("handler output = %q, want LOUD", out)
	}
}

func TestBlocks_luaBlocksRenderThroughSharedPipelineForServedAndExportedPages(t *testing.T) {
	blocks, _ := luaBlocks(t)

	served, err := site.Build(context.Background(), site.Options{
		Source:     sub(t, "content"),
		Mark:       view.DefaultMarkdown(),
		Extensions: []goldmark.Extender{blocks.Extension()},
	})
	if err != nil {
		t.Fatalf("served Build: %v", err)
	}

	defer func() { _ = served.Close() }()

	servedEntry := served.Entry("/index")
	if servedEntry == nil {
		t.Fatal("/index entry missing from served build")
	}

	servedHTML := string(servedEntry.HTML)
	for _, want := range []string{`<p class="greeting">Hello, World!</p>`, `<span class="badge">beta</span>`} {
		if !strings.Contains(servedHTML, want) {
			t.Errorf("served HTML missing %q: %.300q", want, servedHTML)
		}
	}

	out := filepath.Join(t.TempDir(), "dist")
	err = export.Export(context.Background(), export.Options{
		Dir:        "testdata/content",
		Out:        out,
		ThemeDir:   filepath.Join("..", "export", "testdata", "theme"),
		Extensions: []goldmark.Extender{blocks.Extension()},
	})
	if err != nil {
		t.Fatalf("Export with Lua blocks: %v", err)
	}

	exported, err := os.ReadFile(filepath.Join(out, "index", "index.html")) //nolint:gosec // G304: path is under the test's scratch output dir
	if err != nil {
		t.Fatalf("read exported entry: %v", err)
	}

	if !strings.Contains(string(exported), servedHTML) {
		t.Errorf("exported page diverged from served page:\nserved: %.400q\nexported: %.400q", servedHTML, exported)
	}

	if strings.Contains(string(exported), ":::") {
		t.Errorf("exported page leaked block fences: %.300q", exported)
	}
}
