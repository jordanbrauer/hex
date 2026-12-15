package site

import (
	"bytes"
	"html/template"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// LinkResolver maps a wikilink target (a title, alias, slug, or slug tail)
// to a page slug. Render reports unmatched targets through the recorder.
type LinkResolver interface {
	// Resolve returns the slug for target, or ok=false when nothing
	// matches (a red link).
	Resolve(target string) (slug string, ok bool)
}

// Resolver maps normalized wikilink targets to slugs. It is safe to
// mutate between rendering passes (Index the corpus after scanning,
// before rendering) and read-only during a pass.
type Resolver struct {
	m map[string]string
}

// NewResolver returns an empty resolver. Seed it with Add or by
// indexing entries before rendering.
func NewResolver() *Resolver {
	return &Resolver{m: map[string]string{}}
}

// Add registers lookup keys for one page: its title, every alias, the
// full slug, and the slug's final segment. The first registration of a
// key wins, so entries added in title order make earlier pages
// authoritative for colliding names.
func (r *Resolver) Add(title, slug string, aliases []string) {
	r.put(title, slug)

	for _, a := range aliases {
		r.put(a, slug)
	}

	r.put(slug, slug)

	if i := strings.LastIndexByte(slug, '/'); i >= 0 {
		r.put(slug[i+1:], slug)
	}
}

func (r *Resolver) put(key, slug string) {
	key = normalizeTarget(key)
	if key == "" || slug == "" {
		return
	}

	if _, ok := r.m[key]; !ok {
		r.m[key] = slug
	}
}

// Resolve implements LinkResolver.
func (r *Resolver) Resolve(target string) (string, bool) {
	if r == nil {
		return "", false
	}

	slug, ok := r.m[normalizeTarget(target)]

	return slug, ok
}

// normalizeTarget lowercases and collapses separators so
// "Connection-Account", "connection_account", and "Connection Account"
// all resolve to the same page.
func normalizeTarget(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))

	var b strings.Builder

	gap := false

	for _, r := range s {
		if r == '-' || r == '_' || r == ' ' {
			if b.Len() > 0 {
				gap = true
			}

			continue
		}

		if gap {
			b.WriteByte(' ')
			gap = false
		}

		b.WriteRune(r)
	}

	return b.String()
}

// LinkRecorder collects wikilink outcomes during one page render. Reset
// it between pages. A nil recorder is allowed (recording disabled).
type LinkRecorder struct {
	// Outgoing lists resolved target slugs, deduplicated, in first-seen
	// order.
	Outgoing []string

	// Missing lists unresolved target literals (red links),
	// deduplicated, in first-seen order.
	Missing []string

	seenOut  map[string]struct{}
	seenMiss map[string]struct{}
}

// Reset clears the recorder for the next page.
func (r *LinkRecorder) Reset() {
	r.Outgoing = nil
	r.Missing = nil
	r.seenOut = nil
	r.seenMiss = nil
}

func (r *LinkRecorder) resolved(slug string) {
	if r.seenOut == nil {
		r.seenOut = map[string]struct{}{}
	}

	if _, dup := r.seenOut[slug]; dup {
		return
	}

	r.seenOut[slug] = struct{}{}
	r.Outgoing = append(r.Outgoing, slug)
}

func (r *LinkRecorder) missing(target string) {
	if r.seenMiss == nil {
		r.seenMiss = map[string]struct{}{}
	}

	if _, dup := r.seenMiss[target]; dup {
		return
	}

	r.seenMiss[target] = struct{}{}
	r.Missing = append(r.Missing, target)
}

// kindWikilink identifies a rendered [[wikilink]] node.
var kindWikilink = ast.NewNodeKind("Wikilink")

// wikilinkNode is an inline node produced from [[Target|display]]. Its
// child text node carries the display text so generic AST walkers
// (plaintext, TOC extraction) include wikilinks without knowing about
// this extension.
type wikilinkNode struct {
	ast.BaseInline

	Target []byte
}

func (n *wikilinkNode) Kind() ast.NodeKind { return kindWikilink }

func (n *wikilinkNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

type wikilinkParser struct{}

func (wikilinkParser) Trigger() []byte { return []byte{'['} }

func (wikilinkParser) Parse(parent ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if len(line) < 4 || line[0] != '[' || line[1] != '[' {
		return nil
	}

	end := bytes.Index(line[2:], []byte("]]"))
	if end < 0 {
		return nil
	}

	inner := string(line[2 : 2+end])

	target, display := inner, inner

	if i := strings.IndexByte(inner, '|'); i >= 0 {
		target, display = inner[:i], inner[i+1:]
	}

	target = strings.TrimSpace(target)
	display = strings.TrimSpace(display)

	if target == "" {
		return nil
	}

	block.Advance(2 + end + 2)

	node := &wikilinkNode{Target: []byte(target)}
	node.AppendChild(node, ast.NewString([]byte(display)))

	return node
}

type wikilinkRenderer struct {
	resolver LinkResolver
	recorder *LinkRecorder
}

func (r *wikilinkRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindWikilink, r.render)
}

func (r *wikilinkRenderer) render(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}

	n := node.(*wikilinkNode)

	target := string(n.Target)
	display := linkDisplay(n)

	slug, ok := "", false
	if r.resolver != nil {
		slug, ok = r.resolver.Resolve(target)
	}

	if ok {
		if r.recorder != nil {
			r.recorder.resolved(slug)
		}

		w.WriteString(`<a class="wikilink" href="`)       //nolint:errcheck,gosec // G104: buffered by goldmark; Render returns Flush's error
		w.WriteString(template.HTMLEscapeString(slug))    //nolint:errcheck,gosec // G104: buffered by goldmark; Render returns Flush's error
		w.WriteString(`">`)                               //nolint:errcheck,gosec // G104: buffered by goldmark; Render returns Flush's error
		w.WriteString(template.HTMLEscapeString(display)) //nolint:errcheck,gosec // G104: buffered by goldmark; Render returns Flush's error
		w.WriteString(`</a>`)                             //nolint:errcheck,gosec // G104: buffered by goldmark; Render returns Flush's error
	} else {
		if r.recorder != nil {
			r.recorder.missing(target)
		}

		w.WriteString(`<span class="wikilink wikilink--missing">`) //nolint:errcheck,gosec // G104: buffered by goldmark; Render returns Flush's error
		w.WriteString(template.HTMLEscapeString(display))          //nolint:errcheck,gosec // G104: buffered by goldmark; Render returns Flush's error
		w.WriteString(`</span>`)                                   //nolint:errcheck,gosec // G104: buffered by goldmark; Render returns Flush's error
	}

	return ast.WalkSkipChildren, nil
}

// linkDisplay returns the node's display text.
func linkDisplay(n ast.Node) string {
	var b strings.Builder

	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if s, ok := c.(*ast.String); ok {
			b.Write(s.Value)
		}
	}

	return b.String()
}

type wikilinkExtender struct {
	resolver LinkResolver
	recorder *LinkRecorder
}

// Wikilinks returns the goldmark extension that parses [[Target|display]]
// links and renders them as anchors (resolved) or muted spans (red
// links), recording both outcomes on rec when non-nil.
//
// Pass the extension through site.Options.Extensions or view.Markdown.Extensions; the resolver
// is read at render time, so it may be seeded after view's Scan and before
// Render (the two-phase window ADR-0028 provides).
func Wikilinks(resolver LinkResolver, rec *LinkRecorder) goldmark.Extender {
	return &wikilinkExtender{resolver: resolver, recorder: rec}
}

func (e *wikilinkExtender) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithInlineParsers(util.Prioritized(wikilinkParser{}, 50)))
	m.Renderer().AddOptions(renderer.WithNodeRenderers(
		util.Prioritized(&wikilinkRenderer{resolver: e.resolver, recorder: e.recorder}, 100),
	))
}
