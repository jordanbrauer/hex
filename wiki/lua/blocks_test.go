package lua_test

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/yuin/goldmark"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/wiki"
	wikilua "github.com/jordanbrauer/hex/wiki/lua"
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
func buildSite(t *testing.T, blocks *wikilua.Blocks) (*wiki.Site, error) {
	t.Helper()

	return wiki.Build(context.Background(), wiki.Options{
		Source:     sub(t, "content"),
		Extensions: []goldmark.Extender{blocks.Extension()},
	})
}

// luaBlocks loads the fixture Lua scripts into a fresh environment.
func luaBlocks(t *testing.T) (*wikilua.Blocks, *hexlua.Environment) {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	blocks := wikilua.NewBlocks()
	wikilua.Install(env, blocks)

	if err := wikilua.LoadFS(env, sub(t, "scripts")); err != nil {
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

	defer site.Close()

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
	blocks := wikilua.NewBlocks()
	blocks.Register("greeting", func(ctx wikilua.BlockContext) (string, error) {
		return "<strong>" + ctx.Name + ":" + ctx.Args + "</strong>", nil
	})
	blocks.Register("badge", func(ctx wikilua.BlockContext) (string, error) {
		return "<em>" + strings.TrimSpace(ctx.Body) + "</em>", nil
	})

	site, err := buildSite(t, blocks)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	defer site.Close()

	html := string(site.Entry("/index").HTML)

	if !strings.Contains(html, "<strong>greeting:World</strong>") {
		t.Errorf("go handler output missing: %.300q", html)
	}

	if !strings.Contains(html, "<em>beta</em>") {
		t.Errorf("go handler body missing: %.300q", html)
	}
}

func TestBlocks_unknownBlockFailsTheBuild(t *testing.T) {
	_, err := buildSite(t, wikilua.NewBlocks())
	if err == nil || !strings.Contains(err.Error(), `no handler registered for block "greeting"`) {
		t.Fatalf("Build without handlers = %v, want unknown-block error", err)
	}
}

func TestBlocks_handlerErrorsFailTheBuild(t *testing.T) {
	blocks := wikilua.NewBlocks()
	blocks.Register("greeting", func(wikilua.BlockContext) (string, error) {
		return "", errors.New("kaboom")
	})
	blocks.Register("badge", func(wikilua.BlockContext) (string, error) { return "", nil })

	_, err := buildSite(t, blocks)
	if err == nil || !strings.Contains(err.Error(), "kaboom") {
		t.Fatalf("Build with failing handler = %v, want the handler error", err)
	}
}

func TestLoadFS_namesScriptErrors(t *testing.T) {
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	blocks := wikilua.NewBlocks()
	wikilua.Install(env, blocks)

	bad := fstest.MapFS{"broken.lua": {Data: []byte("this is not lua(")}}

	err := wikilua.LoadFS(env, bad)
	if err == nil || !strings.Contains(err.Error(), "broken.lua") {
		t.Fatalf("LoadFS on invalid script = %v, want error naming the file", err)
	}
}

func TestInstall_requiresWikiModuleViaRequire(t *testing.T) {
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	blocks := wikilua.NewBlocks()
	wikilua.Install(env, blocks)

	err := env.ExecString(`
		local wiki = require("wiki")
		wiki.block("shout", function(ctx) return string.upper(ctx.args) end)
	`, "inline.lua")
	if err != nil {
		t.Fatalf("ExecString: %v", err)
	}

	fn, ok := blocks.Handler("shout")
	if !ok {
		t.Fatal("handler not registered from Lua")
	}

	out, err := fn(wikilua.BlockContext{Args: "loud"})
	if err != nil {
		t.Fatalf("handler: %v", err)
	}

	if out != "LOUD" {
		t.Errorf("handler output = %q, want LOUD", out)
	}
}
