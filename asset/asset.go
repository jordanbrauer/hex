// Package asset serves an application's built frontend files and resolves
// template asset URLs (ADR-0023).
//
// hex does not build, bundle, hash, or manifest anything here. The
// application produces its frontend with its own toolchain (esbuild, Vite,
// …) and hands this package the output through an asset.Source: a configured
// hex/disk disk in the common case, or an fs.FS wrapped with FromFS when the
// output is embedded or comes from a theme. When the bundler emits Vite's
// standard manifest, asset() resolves logical entry names to the hashed
// output files; otherwise names pass through unchanged.
//
// Cache behavior: Immutable marks production output (hashed filenames) as
// long-lived-immutable; without it, responses are no-cache for development.
//
// URL behavior: URL returns URLBase + the normalized Prefix + the
// manifest-or-passthrough path. An empty URLBase keeps the URL
// root-relative; a configured CDN or object-storage base is explicit and
// never inferred from the disk.
package asset

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

// DefaultPrefix is the URL prefix assets are served under.
const DefaultPrefix = "/assets/"

// NormalizePrefix canonicalizes an asset URL prefix: an empty prefix becomes
// DefaultPrefix, a leading slash is added when missing, and a trailing slash
// is ensured.
func NormalizePrefix(prefix string) string {
	if prefix == "" {
		prefix = DefaultPrefix
	}

	if !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}

	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	return prefix
}

// ResolvePrefix returns the effective URL prefix for a resolved asset set: the
// set's own prefix wins over an explicit prefix, which wins over DefaultPrefix.
// It is the one precedence rule site wiring uses, so the served route, redirect
// validation, export directory, and template asset() agree.
func ResolvePrefix(set *Assets, explicit string) string {
	if set != nil {
		return set.Prefix()
	}

	return NormalizePrefix(explicit)
}

// URLFunc returns the template asset URL resolver for a resolved set and
// prefix: the set's manifest-aware URL method when a set exists, otherwise a
// plain resolver under ResolvePrefix(nil, explicit). Callers that do not build
// a full set (for example a static export) still get the URL convention owned
// by asset.
func URLFunc(set *Assets, explicit string) func(string) string {
	if set != nil {
		return set.URL
	}

	prefix := ResolvePrefix(nil, explicit)

	return func(name string) string {
		return prefix + strings.TrimPrefix(name, "/")
	}
}

// Source is the narrow read surface asset needs from a built-output tree.
// Both hex/disk.Disk and the adapter returned by FromFS satisfy it. Paths are
// forward-slash-separated, relative to the source root, and never start with
// a slash.
type Source interface {
	// Get reads the entire file at path into memory. The package uses it for
	// small files such as a bundler manifest.
	Get(ctx context.Context, path string) ([]byte, error)

	// Reader opens the file at path for streaming reads. The caller must
	// Close it.
	Reader(ctx context.Context, path string) (io.ReadCloser, error)

	// Size returns the byte length of the file at path. It must return an
	// error for a missing path or a directory; the handler relies on that to
	// reject directory requests.
	Size(ctx context.Context, path string) (int64, error)

	// LastModified returns the modification time of the file at path.
	LastModified(ctx context.Context, path string) (time.Time, error)
}

// FromFS adapts an fs.FS to a Source. Use it for embedded output
// (//go:embed all:dist), theme files, or a union of filesystems; a nil fs.FS
// yields a nil Source, which New rejects.
func FromFS(fsys fs.FS) Source {
	if fsys == nil {
		return nil
	}

	return fsSource{fsys: fsys}
}

// fsSource adapts an fs.FS to the Source read surface.
type fsSource struct {
	fsys fs.FS
}

// Get reads the file at path.
func (s fsSource) Get(_ context.Context, name string) ([]byte, error) {
	return fs.ReadFile(s.fsys, name)
}

// Reader opens the file at path, rejecting directories.
func (s fsSource) Reader(_ context.Context, name string) (io.ReadCloser, error) {
	f, err := s.fsys.Open(name)
	if err != nil {
		return nil, err
	}

	st, err := f.Stat()
	if err != nil {
		_ = f.Close()

		return nil, err
	}

	if st.IsDir() {
		_ = f.Close()

		return nil, fmt.Errorf("asset: %q is a directory", name)
	}

	return f, nil
}

// Size reports the file's byte length, rejecting directories.
func (s fsSource) Size(_ context.Context, name string) (int64, error) {
	st, err := fs.Stat(s.fsys, name)
	if err != nil {
		return 0, err
	}

	if st.IsDir() {
		return 0, fmt.Errorf("asset: %q is a directory", name)
	}

	return st.Size(), nil
}

// LastModified reports the file's modification time, rejecting directories.
func (s fsSource) LastModified(_ context.Context, name string) (time.Time, error) {
	st, err := fs.Stat(s.fsys, name)
	if err != nil {
		return time.Time{}, err
	}

	if st.IsDir() {
		return time.Time{}, fmt.Errorf("asset: %q is a directory", name)
	}

	return st.ModTime(), nil
}

// Options configures a set of served assets.
type Options struct {
	// Source is the built-output root supplied by the application — a
	// configured hex/disk disk, or FromFS over an embedded or merged
	// filesystem. Required.
	Source Source

	// Prefix is the URL prefix the handler serves under. Defaults to
	// "/assets/".
	Prefix string

	// URLBase is prepended to Prefix when URL resolves a name, e.g. an
	// explicit "https://cdn.example.com" for a CDN deployment. Empty keeps
	// URLs root-relative. Trailing slashes are trimmed.
	URLBase string

	// Immutable enables long-lived immutable caching (production builds
	// with content-hashed filenames). Leave false in development.
	Immutable bool

	// ManifestPath is the bundler manifest inside Source, relative to the
	// source root, when the toolchain emits one (Vite: "manifest.json" or
	// ".vite/manifest.json"). Empty disables manifest resolution and makes
	// URL() pass names through.
	ManifestPath string
}

// Assets serves one application's built frontend.
type Assets struct {
	source    Source
	prefix    string
	urlBase   string
	immutable bool
	manifest  map[string]string // manifest key → file path within Source
}

// viteEntry is the standard Vite manifest entry shape this package reads.
type viteEntry struct {
	File string `json:"file"`
}

// New validates the options and loads the bundler manifest when configured.
func New(opts Options) (*Assets, error) {
	if opts.Source == nil {
		return nil, errors.New("asset: Options.Source is required")
	}

	a := &Assets{
		source:    opts.Source,
		prefix:    NormalizePrefix(opts.Prefix),
		urlBase:   strings.TrimRight(opts.URLBase, "/"),
		immutable: opts.Immutable,
	}

	if opts.ManifestPath != "" {
		manifest, err := loadManifest(opts.Source, opts.ManifestPath)
		if err != nil {
			return nil, err
		}

		a.manifest = manifest
	}

	return a, nil
}

// loadManifest reads a standard Vite manifest into key → file pairs.
func loadManifest(src Source, path string) (map[string]string, error) {
	data, err := src.Get(context.Background(), path)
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
// tolerated on either form. The result is URLBase + prefix + path, where
// URLBase is whatever the application configured (empty for root-relative
// URLs).
func (a *Assets) URL(name string) string {
	name = strings.TrimPrefix(name, "/")

	if file, ok := a.manifest[name]; ok {
		return a.urlBase + a.prefix + strings.TrimPrefix(file, "/")
	}

	return a.urlBase + a.prefix + name
}

// Prefix returns the normalized URL prefix (with leading and trailing
// slashes).
func (a *Assets) Prefix() string { return a.prefix }

// WithFallback returns a copy of the set that serves this set's files first
// and falls back to fallback for names this set cannot serve. Prefix, URLBase,
// cache policy and manifest resolution are unchanged, so a project frontend
// can override individual files in a theme bundle without giving up its own
// URL convention. A nil fallback returns the set unchanged. The receiver is
// not modified.
func (a *Assets) WithFallback(fallback Source) *Assets {
	if fallback == nil {
		return a
	}

	clone := *a
	clone.source = layeredSource{a.source, fallback}

	return &clone
}

// layeredSource resolves a path from the first source that has it. The
// fallback is only consulted when the primary errors, which makes an earlier
// layer authoritative for every name it carries.
type layeredSource []Source

// Get reads the path from the first source that has it.
func (s layeredSource) Get(ctx context.Context, path string) ([]byte, error) {
	return first(s, func(src Source) ([]byte, error) { return src.Get(ctx, path) })
}

// Reader opens the path from the first source that has it, rejecting
// directories.
func (s layeredSource) Reader(ctx context.Context, path string) (io.ReadCloser, error) {
	return first(s, func(src Source) (io.ReadCloser, error) { return src.Reader(ctx, path) })
}

// Size reports the path's length from the first source that has it.
func (s layeredSource) Size(ctx context.Context, path string) (int64, error) {
	return first(s, func(src Source) (int64, error) { return src.Size(ctx, path) })
}

// LastModified reports the path's modification time from the first source
// that has it.
func (s layeredSource) LastModified(ctx context.Context, path string) (time.Time, error) {
	return first(s, func(src Source) (time.Time, error) { return src.LastModified(ctx, path) })
}

// first returns the first layered source's successful result, or the first
// error when every layer fails. An empty layer list reports fs.ErrNotExist.
func first[T any](layers []Source, read func(Source) (T, error)) (T, error) {
	var firstErr error

	for _, src := range layers {
		v, err := read(src)
		if err == nil {
			return v, nil
		}

		if firstErr == nil {
			firstErr = err
		}
	}

	if firstErr == nil {
		firstErr = fs.ErrNotExist
	}

	var zero T

	return zero, firstErr
}

// Handler serves the built files under the prefix with the configured cache
// behavior. Unknown paths 404; requests cannot escape the source root.
func (a *Assets) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(r.URL.Path, a.prefix)), "/")
		if name == "" || name == "." {
			http.NotFound(w, r)

			return
		}

		// Source has no Stat: Size is the contract's file-vs-directory
		// check, so a directory request is a 404 rather than a 200 followed
		// by a copy error.
		if _, err := a.source.Size(r.Context(), name); err != nil {
			http.NotFound(w, r)

			return
		}

		f, err := a.source.Reader(r.Context(), name)
		if err != nil {
			http.NotFound(w, r)

			return
		}

		defer func() { _ = f.Close() }()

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
	case ".webmanifest":
		return "application/manifest+json"
	default:
		if ct := mime.TypeByExtension(ext); ct != "" {
			return ct
		}

		return ""
	}
}
