// Package preview serves a documentation site for development: it boots a
// complete hex application in-process around a markdown content tree and serves
// the rendered site in the foreground, rebuilding it when the profile's source
// files change.
//
// It is the live half of the site tooling. `hex gen docs --serve` is the
// app-facing entry point, and `hex gen docs --serve --watch` rebuilds on
// source edits; both resolve the unified docs profile (content, site.toml
// markdown/search overrides, theme, assets, hooks and Lua blocks) through
// sitecfg.ResolveProfile, the same construction path static export uses, so a
// project that previews correctly also exports correctly. Every reload runs
// through that profile builder, and the watcher fingerprints the content tree,
// site.toml, theme templates/assets, project frontend, and script source.
//
// The kernel is dedicated to the preview: config, search, optional MCP, site,
// and web providers, in that order. The CLI that mounts the command keeps its
// own kernel untouched.
package preview

import (
	"context"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/jordanbrauer/hex"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	hexlog "github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/mcp"
	mcpprovider "github.com/jordanbrauer/hex/mcp/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
	searchprovider "github.com/jordanbrauer/hex/search/provider"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/site/lua"
	siteprovider "github.com/jordanbrauer/hex/site/provider"
	"github.com/jordanbrauer/hex/site/sitecfg"
	"github.com/jordanbrauer/hex/web"
	webprovider "github.com/jordanbrauer/hex/web/provider"
)

// Options configures Serve.
type Options struct {
	// Dir is the content tree.
	Dir string

	// Source, when set, is the content filesystem preview serves instead of
	// os.DirFS(Dir). Dir may still anchor relative layout paths and the
	// watcher roots.
	Source fs.FS

	// Addr is the listen address. Empty defaults to ":8080". When
	// Listener is set, the actual bound address wins.
	Addr string

	// Listener, when non-nil, is a pre-bound listener the preview serves on
	// instead of binding Addr itself. Serve takes ownership and closes it
	// when it returns. Callers that need the base URL before startup can bind
	// the listener first and read its address, avoiding a close-then-rebind
	// race.
	Listener net.Listener

	// Title overrides the site title (site.toml's title is the
	// fallback, then the humanized directory name).
	Title string

	// ThemeDir is the theme directory. Defaults through
	// sitecfg.ResolveLayout: site.toml's theme key, then <Dir>/theme, then
	// <Dir>/../theme.
	ThemeDir string

	// AssetsDir, when set, serves a built frontend directory under the
	// asset prefix (overrides same-named theme assets). Defaults through
	// sitecfg.ResolveLayout: site.toml's assets key, then <Dir>/../public,
	// then <Dir>/public.
	AssetsDir string

	// AssetPrefix overrides the URL prefix assets are served under. When
	// empty, the content site.toml's asset_prefix key applies, then the
	// default "/assets/". Redirect validation reserves the resolved prefix.
	AssetPrefix string

	// Dev marks the preview as a development session. The site's assets
	// are always served revalidating (their URLs are not content-hashed
	// yet), so the command layer uses Dev to turn watching on by default.
	Dev bool

	// Watch rebuilds the site when the profile's source files change.
	Watch bool

	// MCP exposes the site's read-only MCP tools (search_wiki, get_entry,
	// list_sections, list_tags) by registering mcp/provider in the serve
	// kernel. Off by default: serving a site opens no MCP endpoint unless
	// asked.
	MCP bool

	// Hooks is the optional hook registry the preview profile builds through.
	// Nil creates a fresh registry populated by scripts from Scripts.
	Hooks *hooks.Registry

	// Blocks is the optional Lua block registry. Nil creates a fresh registry
	// populated by scripts from Scripts.
	Blocks *lua.Blocks

	// Scripts is the Lua script source loaded into the profile. Nil defaults
	// to the content source FS, matching site/export's same-Source
	// convention.
	Scripts fs.FS
}

// Serve boots the site application described by opts and blocks until ctx is
// cancelled or the process receives SIGINT or SIGTERM, then shuts the kernel
// down.
func Serve(ctx context.Context, opts Options) error {
	if opts.Listener != nil {
		defer func() { _ = opts.Listener.Close() }()

		opts.Addr = opts.Listener.Addr().String()
	}

	profileOpts := sitecfg.ProfileOptions{
		Dir:         opts.Dir,
		Source:      opts.Source,
		Title:       opts.Title,
		ThemeDir:    opts.ThemeDir,
		AssetsDir:   opts.AssetsDir,
		AssetPrefix: opts.AssetPrefix,
		Hooks:       opts.Hooks,
		Blocks:      opts.Blocks,
		Scripts:     opts.Scripts,
	}

	initial, err := sitecfg.ResolveProfile(cloneProfileRegistries(profileOpts))
	if err != nil {
		return fmt.Errorf("site preview: %w", err)
	}

	if opts.Listener == nil {
		if opts.Addr == "" {
			opts.Addr = ":8080"
		}

		listener, listenErr := net.Listen("tcp", opts.Addr)
		if listenErr != nil {
			_ = initial.Close()

			return fmt.Errorf("site preview: listen %s: %w", opts.Addr, listenErr)
		}

		opts.Listener = listener
		opts.Addr = listener.Addr().String()
		defer func() { _ = opts.Listener.Close() }()
	}

	gate := newReadyListener(opts.Listener)
	opts.Listener = gate

	builder := newProfileBuilder(profileOpts, initial)

	var watcherBaseline map[string]fileState
	if opts.Watch {
		watcherBaseline, err = scanSources(builder.Roots())
		if err != nil {
			hexlog.Warn("site: watch scan", "dirs", builder.Roots(), "error", err)
		}
	}

	siteProvider := &siteprovider.Provider{Profile: builder.Resolve}

	kernel, err := boot(ctx, opts, initial, siteProvider)
	if err != nil {
		_ = initial.Close()

		return err
	}

	defer shutdown(kernel)

	sig, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	logServing(opts, initial)

	if err := logMCP(kernel, opts); err != nil {
		return err
	}

	if opts.Watch {
		defer startWatcher(sig, builder.Roots, siteProvider, watcherBaseline)()
	}

	gate.Open()

	<-sig.Done()
	hexlog.Info("site: shutdown signalled")

	return nil
}

// profileBuilder resolves the preview's unified docs profile for boot and
// every reload, reusing the initial resolution and exposing the current
// watcher roots as the profile's layout changes.
type profileBuilder struct {
	mu      sync.Mutex
	opts    sitecfg.ProfileOptions
	initial *sitecfg.Profile
	roots   []string
	dir     string
}

// newProfileBuilder returns a builder that hands initial to the first Resolve
// call and resolves fresh profiles from opts afterwards.
func newProfileBuilder(opts sitecfg.ProfileOptions, initial *sitecfg.Profile) *profileBuilder {
	b := &profileBuilder{opts: opts, initial: initial, dir: opts.Dir}
	b.setRoots(initial)

	return b
}

// Resolve returns the initial profile once, then resolves a fresh profile
// through sitecfg.ResolveProfile on each reload.
func (b *profileBuilder) Resolve(context.Context) (*sitecfg.Profile, error) {
	b.mu.Lock()
	if b.initial != nil {
		prof := b.initial
		b.initial = nil
		b.mu.Unlock()

		return prof, nil
	}
	b.mu.Unlock()

	prof, err := sitecfg.ResolveProfile(cloneProfileRegistries(b.opts))
	if err != nil {
		return nil, err
	}

	b.setRoots(prof)

	return prof, nil
}

// cloneProfileRegistries gives each resolve its own registry and block set
// cloned from caller-supplied ones, so a reload can re-register scripts into a
// fresh writable registry while preserving caller Go hooks and handlers.
func cloneProfileRegistries(opts sitecfg.ProfileOptions) sitecfg.ProfileOptions {
	if opts.Hooks != nil {
		opts.Hooks = opts.Hooks.Clone()
	}

	if opts.Blocks != nil {
		opts.Blocks = opts.Blocks.Clone()
	}

	return opts
}

// setRoots records the content, theme, and built-frontend paths the watcher
// fingerprints.
func (b *profileBuilder) setRoots(prof *sitecfg.Profile) {
	candidates := make([]string, 0, 3)
	if b.dir != "" {
		candidates = append(candidates, b.dir)
	}

	if prof != nil {
		if prof.Layout.Theme != "" {
			candidates = append(candidates, prof.Layout.Theme)
		}

		if prof.Layout.Assets != "" {
			candidates = append(candidates, prof.Layout.Assets)
		}
	}

	seen := make(map[string]struct{}, len(candidates))
	roots := make([]string, 0, len(candidates))

	for _, root := range candidates {
		clean := filepath.Clean(root)
		if _, ok := seen[clean]; ok {
			continue
		}

		seen[clean] = struct{}{}

		roots = append(roots, clean)
	}

	b.mu.Lock()
	b.roots = roots
	b.mu.Unlock()
}

// Roots returns a copy of the current watcher root directories.
func (b *profileBuilder) Roots() []string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return append([]string(nil), b.roots...)
}

// boot registers and bootstraps the in-process site kernel: config, search,
// optional mcp, site, web — in that order.
func boot(ctx context.Context, opts Options, prof *sitecfg.Profile, siteProvider *siteprovider.Provider) (*hex.App, error) {
	cfg := memFS{
		"site.toml":   []byte(sitecfg.SiteConfig(prof.Info.Title, opts.Dev, prof.Sections)),
		"server.toml": []byte(sitecfg.ServerConfig(opts.Addr)),
	}

	// Embedded provider defaults, lowest priority first.
	sources := []fs.FS{
		siteprovider.Configs(),
		webprovider.Configs(),
		searchprovider.Configs(),
	}

	// Boot order follows registration order: config, search, mcp, site, web.
	// The site provider mounts its routes and registers its MCP tools in
	// Boot, so it must come after search (its Register resolves the "search"
	// binding) and after mcp (whose Register binds "mcp", the tools' target),
	// and before web, whose Boot starts accepting requests — otherwise a
	// client can hit the router while routes and tools are still being
	// inserted.
	providers := []hexprovider.Service{
		&searchprovider.Provider{},
	}

	if opts.MCP {
		sources = append(sources, mcpprovider.Configs())
		providers = append(providers, &mcpprovider.Provider{})
	}

	providers = append(providers, siteProvider, &webprovider.Provider{
		ExtraOptions: web.Options{Listener: opts.Listener},
	})

	// Generated overrides win (highest priority last).
	sources = append(sources, cfg)

	// Config first: every other provider resolves the store in Register.
	providers = append([]hexprovider.Service{
		&configprovider.Provider{Sources: sources},
	}, providers...)

	kernel := hex.New()

	if err := kernel.Register(providers...); err != nil {
		return nil, fmt.Errorf("site preview: register providers: %w", err)
	}

	if err := kernel.Bootstrap(ctx); err != nil {
		return nil, fmt.Errorf("site preview: bootstrap: %w", err)
	}

	return kernel, nil
}

// logServing records the resolved site description.
func logServing(opts Options, prof *sitecfg.Profile) {
	logArgs := []any{
		"dir", opts.Dir, "addr", opts.Addr, "title", prof.Info.Title, "sections", len(prof.Sections), "theme", prof.Layout.Theme,
	}

	if prof.Layout.Assets != "" {
		logArgs = append(logArgs, "assets", prof.Layout.Assets)
	}

	hexlog.Info("site: serving", logArgs...)
}

// logMCP records the exposed MCP endpoint, when there is one.
func logMCP(kernel *hex.App, opts Options) error {
	if !opts.MCP {
		return nil
	}

	server, err := container.Make[*mcp.Server](kernel, "mcp")
	if err != nil {
		return fmt.Errorf("site preview: resolve mcp server: %w", err)
	}

	hexlog.Info("site: MCP endpoint exposed",
		"addr", opts.Addr, "path", server.Path())

	return nil
}

// startWatcher runs the profile-source watcher until sig is cancelled. The
// returned function waits for the watcher goroutine to exit.
func startWatcher(sig context.Context, roots func() []string, siteProvider *siteprovider.Provider, baseline map[string]fileState) func() {
	var wg sync.WaitGroup

	hexlog.Info("site: watching for content changes",
		"dirs", roots(), "interval", watchInterval, "debounce", watchDebounce)

	wg.Add(1)

	go func() {
		defer wg.Done()

		watchFrom(sig, roots, func(ctx context.Context) (int, error) {
			if err := siteProvider.Reload(ctx); err != nil {
				return 0, err
			}

			return len(siteProvider.Site().Entries()), nil
		}, baseline)
	}()

	return wg.Wait
}

// readyListener delays Accept until Open is called, so preview startup logs
// and watcher setup are complete before the first HTTP request can arrive.
type readyListener struct {
	net.Listener

	ready chan struct{}
	once  sync.Once
}

func newReadyListener(listener net.Listener) *readyListener {
	return &readyListener{Listener: listener, ready: make(chan struct{})}
}

func (l *readyListener) Accept() (net.Conn, error) {
	<-l.ready

	return l.Listener.Accept()
}

func (l *readyListener) Open() {
	l.once.Do(func() { close(l.ready) })
}

func (l *readyListener) Close() error {
	l.Open()

	return l.Listener.Close()
}

// shutdown drains the kernel with a bounded context.
func shutdown(kernel *hex.App) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := kernel.Shutdown(ctx); err != nil {
		hexlog.Error("site: shutdown", "error", err)
	}
}
