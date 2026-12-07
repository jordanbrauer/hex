// Package asset serves an application's built frontend files and resolves
// template asset URLs (ADR-0023).
//
// hex does not build, bundle, hash, or manifest anything here. The
// application produces its frontend with its own toolchain (esbuild, Vite,
// …) and hands this package the output root via Options.FS — an os.DirFS in
// development, or an fs.FS the application embeds if it chooses. When the
// bundler emits Vite's standard manifest, asset() resolves logical entry
// names to the hashed output files; otherwise names pass through unchanged.
//
// Cache behavior: Immutable marks production output (hashed filenames) as
// long-lived-immutable; without it, responses are no-cache for development.
package asset

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// DefaultPrefix is the URL prefix assets are served under.
const DefaultPrefix = "/assets/"

// Options configures a set of served assets.
type Options struct {
	// FS is the built-output root supplied by the application — the
	// framework never assumes embedding. Required.
	FS fs.FS

	// Prefix is the URL prefix the handler serves under. Defaults to
	// "/assets/".
	Prefix string

	// Immutable enables long-lived immutable caching (production builds
	// with content-hashed filenames). Leave false in development.
	Immutable bool

	// ManifestPath is the bundler manifest inside FS, when the toolchain
	// emits one (Vite: "manifest.json" or ".vite/manifest.json"). Empty
	// disables manifest resolution and makes URL() pass names through.
	ManifestPath string
}

// Assets serves one application's built frontend.
type Assets struct {
	fsys      fs.FS
	prefix    string
	immutable bool
	manifest  map[string]string // manifest key → file path within FS
}

// viteEntry is the standard Vite manifest entry shape this package reads.
type viteEntry struct {
	File string `json:"file"`
}

// New validates the options and loads the bundler manifest when configured.
func New(opts Options) (*Assets, error) {
	if opts.FS == nil {
		return nil, errors.New("asset: Options.FS is required")
	}

	prefix := opts.Prefix
	if prefix == "" {
		prefix = DefaultPrefix
	}

	if !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}

	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	a := &Assets{fsys: opts.FS, prefix: prefix, immutable: opts.Immutable}

	if opts.ManifestPath != "" {
		manifest, err := loadManifest(opts.FS, opts.ManifestPath)
		if err != nil {
			return nil, err
		}

		a.manifest = manifest
	}

	return a, nil
}

// loadManifest reads a standard Vite manifest into key → file pairs.
func loadManifest(fsys fs.FS, path string) (map[string]string, error) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil, fmt.Errorf("asset: read manifest %s: %w", path, err)
	}

	var raw map[string]viteEntry
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("asset: parse manifest %s: %w", path, err)
	}

	out := make(map[string]string, len(raw))
	for key, entry := range raw {
		if entry.File != "" {
			out[key] = entry.File
		}
	}

	return out, nil
}

// URL resolves a template asset reference. With a manifest loaded, name is
// the manifest key (e.g. "src/app.js") and resolves to the hashed output;
// otherwise it is served as-is under the prefix. Leading slashes are
// tolerated on either form.
func (a *Assets) URL(name string) string {
	name = strings.TrimPrefix(name, "/")

	if file, ok := a.manifest[name]; ok {
		return a.prefix + strings.TrimPrefix(file, "/")
	}

	return a.prefix + name
}

// Prefix returns the normalized URL prefix (with leading and trailing
// slashes).
func (a *Assets) Prefix() string { return a.prefix }

// Handler serves the built files under the prefix with the configured cache
// behavior. Unknown paths 404; requests cannot escape the FS root.
func (a *Assets) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(r.URL.Path, a.prefix)), "/")
		if name == "" || name == "." {
			http.NotFound(w, r)

			return
		}

		f, err := a.fsys.Open(name)
		if err != nil {
			http.NotFound(w, r)

			return
		}

		defer func() { _ = f.Close() }()

		st, err := f.Stat()
		if err != nil || st.IsDir() {
			http.NotFound(w, r)

			return
		}

		if a.immutable {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}

		if ct := contentType(path.Ext(name)); ct != "" {
			w.Header().Set("Content-Type", ct)
		}

		w.WriteHeader(http.StatusOK)

		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, f)
		}
	})
}

// contentType maps common frontend extensions to media types.
func contentType(ext string) string {
	switch ext {
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".woff2":
		return "font/woff2"
	case ".json":
		return "application/json"
	default:
		if ct := mime.TypeByExtension(ext); ct != "" {
			return ct
		}

		return ""
	}
}
