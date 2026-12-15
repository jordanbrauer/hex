package web

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/labstack/echo/v5"
)

// StaticOptions configures embedded static asset serving. See Server.Static.
type StaticOptions struct {
	// FS is the filesystem assets are served from — typically an embed.FS
	// so a single binary ships its own CSS/JS/images. Required.
	FS fs.FS

	// Prefix is the URL prefix assets are mounted under. Defaults to
	// "/static/". A missing leading or trailing slash is added.
	Prefix string

	// Cache is the Cache-Control header value applied to served assets.
	// Defaults to "no-cache" (revalidate every request). Use
	// "public, max-age=31536000, immutable" for content-hashed filenames.
	Cache string

	// SPAFallback, when non-empty, is a file within FS served (with
	// no-cache) for any request under Prefix that matches no asset —
	// the single-page-app entry point pattern. Empty means unmatched
	// requests 404.
	SPAFallback string
}

// Static mounts embedded static-file serving on the server per ADR-0018:
// files come from an fs.FS (not the OS filesystem), so self-contained
// binaries can ship their own. It is the hand-authored public-files and SPA
// fallback path; built frontend output is hex/asset's job, mounted by
// hex/web/provider under an asset prefix.
//
// Requests are path-cleaned before lookup; traversal segments cannot
// escape the FS root. Files are served via http.ServeContent, so Range
// and If-Modified-Since requests work, and Content-Type is derived from
// the file extension.
func (s *Server) Static(o StaticOptions) error {
	if o.FS == nil {
		return errors.New("web: StaticOptions.FS is required")
	}

	prefix := o.Prefix
	if prefix == "" {
		prefix = "/static/"
	}

	if !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}

	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	cache := o.Cache
	if cache == "" {
		cache = "no-cache"
	}

	serve := func(c *echo.Context) error {
		// Clean against a rooted path so ".." segments collapse instead
		// of escaping; fs.FS paths are always slash-separated.
		name := strings.TrimPrefix(path.Clean("/"+c.Param("*")), "/")

		if name != "" && name != "." {
			if err := serveFSFile(c, o.FS, name, cache); err == nil {
				return nil
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}

		if o.SPAFallback != "" {
			// The SPA entry point must revalidate — it references
			// hashed assets that change under it.
			return serveFSFile(c, o.FS, o.SPAFallback, "no-cache")
		}

		return echo.ErrNotFound
	}

	route := prefix + "*"
	s.e.GET(route, serve)
	s.e.HEAD(route, serve)

	return nil
}

// serveFSFile writes the named file from fsys to the response with the
// given Cache-Control. Returns fs.ErrNotExist when the name is missing or
// a directory, so callers can fall through to SPA handling.
func serveFSFile(c *echo.Context, fsys fs.FS, name string, cache string) error {
	f, err := fsys.Open(name)
	if err != nil {
		return err
	}

	defer func() { _ = f.Close() }()

	st, err := f.Stat()
	if err != nil {
		return err
	}

	if st.IsDir() {
		return fs.ErrNotExist
	}

	// ServeContent needs a ReadSeeker. embed.FS and os.DirFS files
	// provide one; buffer anything that doesn't.
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		data, err := io.ReadAll(f)
		if err != nil {
			return err
		}

		rs = bytes.NewReader(data)
	}

	c.Response().Header().Set("Cache-Control", cache)
	http.ServeContent(c.Response(), c.Request(), st.Name(), st.ModTime(), rs)

	return nil
}
