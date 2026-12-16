package site

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/jordanbrauer/hex/asset"
)

// NormalizeRedirectPath canonicalizes a route path used as a redirect source or
// target: surrounding whitespace is trimmed, a leading "/" is added, and
// duplicate or trailing slashes are cleaned ("/guides//install/" becomes
// "/guides/install"). The site root stays "/"; an empty path normalizes to "".
func NormalizeRedirectPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}

	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}

	return path.Clean(p)
}

// redirectReservedRoutes are the exact routes the engine serves itself. A
// redirect source may not claim one: the site already answers it, and a
// redirect would either lose to the route or shadow it in a static host.
var redirectReservedRoutes = map[string]string{
	"/":                  "the site root",
	"/404.html":          "the not-found page",
	"/api":               "the API docs page",
	"/api/graph":         "the link-graph endpoint",
	"/graph.json":        "the exported link graph",
	"/lexicon":           "the A–Z index",
	"/search":            "the search page",
	"/search-index.json": "the search payload",
	"/stats":             "the stats page",
	"/tags":              "the tag index",
}

// redirectReservedPrefixes are the route trees the engine owns besides the
// asset tree, which is reserved under the site's configured asset prefix. The
// bare prefix ("/tag") is reserved too: a static host serves <prefix>/index.html
// there, so it is already a route in the exported artifact.
var redirectReservedPrefixes = map[string]string{
	"/tag/": "a tag page",
}

// reservedRedirectRoute reports whether p is a route the engine serves, and
// names it for the build error. assetPrefix is already normalized.
func reservedRedirectRoute(p, assetPrefix string) (string, bool) {
	if what, ok := redirectReservedRoutes[p]; ok {
		return what, true
	}

	if p == strings.TrimSuffix(assetPrefix, "/") || strings.HasPrefix(p, assetPrefix) {
		return "the asset tree", true
	}

	for prefix, what := range redirectReservedPrefixes {
		if p == strings.TrimSuffix(prefix, "/") || strings.HasPrefix(p, prefix) {
			return what, true
		}
	}

	return "", false
}

// pendingRedirect is one declared redirect before the corpus-wide checks, kept
// with the origin that declared it so a validation error names the source file
// (or the programmatic declaration).
type pendingRedirect struct {
	Redirect
	origin string
}

// redirectValidator holds the corpus-wide facts a redirect source must not
// collide with and the sources already claimed.
type redirectValidator struct {
	assetPrefix   string
	bySlug        map[string]*Entry
	sectionRoutes map[string]string // normalized source -> canonical prefix
	byFrom        map[string]pendingRedirect
}

// add validates one source and target pair and records it. It returns the
// canonical target route (an entry slug or a section prefix), so a redirect
// always points at a live route rather than at a raw declaration.
func (v *redirectValidator) add(origin, rawFrom, rawTo string) (Redirect, error) {
	from := NormalizeRedirectPath(rawFrom)

	switch from {
	case "":
		return Redirect{}, fmt.Errorf("site: %s: redirect has an empty source", origin)
	case "/":
		return Redirect{}, fmt.Errorf("site: %s: redirect source %q is the site root", origin, rawFrom)
	}

	if strings.ContainsAny(from, "?#") {
		return Redirect{}, fmt.Errorf("site: %s: redirect source %q must be a plain path with no query or fragment", origin, from)
	}

	if what, reserved := reservedRedirectRoute(from, v.assetPrefix); reserved {
		return Redirect{}, fmt.Errorf("site: %s: redirect source %q collides with %s", origin, from, what)
	}

	if path.Ext(from) != "" {
		return Redirect{}, fmt.Errorf("site: %s: redirect source %q must be an extensionless route path", origin, from)
	}

	to := NormalizeRedirectPath(rawTo)
	if to == "" {
		return Redirect{}, fmt.Errorf("site: %s: redirect source %q has an empty target", origin, from)
	}

	canonical, ok := v.target(to)
	if !ok {
		return Redirect{}, fmt.Errorf("site: %s: redirect source %q targets unknown route %q", origin, from, rawTo)
	}

	if from == canonical {
		return Redirect{}, fmt.Errorf("site: %s: redirect source %q is a self-redirect", origin, from)
	}

	if other, taken := v.bySlug[from]; taken {
		return Redirect{}, fmt.Errorf("site: %s: redirect source %q is the slug of %s", origin, from, other.SourcePath)
	}

	if _, taken := v.sectionRoutes[from]; taken {
		return Redirect{}, fmt.Errorf("site: %s: redirect source %q is a section landing route", origin, from)
	}

	if other, dup := v.byFrom[from]; dup {
		return Redirect{}, fmt.Errorf("site: %s: redirect source %q is already declared by %s", origin, from, other.origin)
	}

	redirect := Redirect{From: from, To: canonical}
	v.byFrom[from] = pendingRedirect{Redirect: redirect, origin: origin}

	return redirect, nil
}

// target resolves a normalized target route to its canonical form: the entry's
// slug, or the section's declared prefix.
func (v *redirectValidator) target(to string) (string, bool) {
	if entry := v.bySlug[to]; entry != nil {
		return entry.Slug, true
	}

	prefix, ok := v.sectionRoutes[to]

	return prefix, ok
}

// collectRedirects validates every declared redirect — an entry's
// redirect_from list plus the build's programmatic Options.Redirects — and
// returns them in source order. It runs once the published entry list is final
// (site.entries may suppress a page), so a redirect always targets a route the
// site serves.
//
// A source must be an extensionless route path after normalization and must
// not be the site root, a reserved route (including the configured asset
// prefix), a section landing route, any entry's slug, its own target, or
// another redirect's source. A target must resolve to a published entry or a
// configured section. The build fails with the declaring file's path otherwise.
// assetPrefix is normalized here; an empty value reserves the default
// "/assets/" tree.
func collectRedirects(entries []*Entry, sections []Section, declared []Redirect, assetPrefix string) ([]Redirect, error) {
	v := &redirectValidator{
		assetPrefix:   asset.NormalizePrefix(assetPrefix),
		bySlug:        make(map[string]*Entry, len(entries)),
		sectionRoutes: make(map[string]string, len(sections)),
		byFrom:        make(map[string]pendingRedirect, len(entries)+len(declared)),
	}

	for _, e := range entries {
		v.bySlug[e.Slug] = e
	}

	for _, sec := range sections {
		if norm := NormalizeRedirectPath(sec.Prefix); norm != "" && norm != "/" {
			v.sectionRoutes[norm] = sec.Prefix
		}
	}

	out := make([]Redirect, 0, len(entries)+len(declared))

	for _, e := range entries {
		for _, raw := range e.Meta.RedirectFrom {
			redirect, err := v.add(e.SourcePath, raw, e.Slug)
			if err != nil {
				return nil, err
			}

			out = append(out, redirect)
		}
	}

	for _, d := range declared {
		redirect, err := v.add("redirect declaration", d.From, d.To)
		if err != nil {
			return nil, err
		}

		out = append(out, redirect)
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].From < out[j].From })

	return out, nil
}
