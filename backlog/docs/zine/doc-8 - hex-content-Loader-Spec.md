---
id: doc-8
title: hex-content Loader Spec
type: specification
created_date: '2026-12-04T22:46:00Z'
---

# hex/content — loader & goldmark wiring (implementation detail)

> Code-level companion to [ADR-0019](../../../docs/adr/0019-hex-content.md). Illustrative,
> not final source. Deps: `goldmark`, `goldmark-highlighting`, `chroma/v2`,
> `yaml.v3`.

## Shape

```
lsrc = os/embed fs.FS
  └─ Scan  ─ wal k → split frontmatter → parse YAML        → []Page{Meta,Frontmatter,Path,Slug}
  └─ [caller builds cross-file resolver from []Page]
  └─ Render ─ for each Page: goldmark(markdown) → HTML      → []Page{+HTML,+PlainText,+TOC}
                                              → AST walk      → TOC, PlainText
```

Frontmatter is decoded, **not** discarded. Rendering is a second pass so
`[[Wikilinks]]` (an engine extension) can resolve against the full index.

## Frontmatter

Split on the leading `---` fence, parse the YAML block with `yaml.v3`, keep the
raw bytes for callers that need key order (`yaml.MapSlice`).

```go
package content

import (
	"bytes"
	"fmt"
	"gopkg.in/yaml.v3"
)

var fence = []byte("---")

// splitFrontmatter returns (meta, rawYAML, body). No fence → empty meta.
func splitFrontmatter(src []byte) (map[string]any, []byte, []byte, error) {
	s := bytes.TrimLeft(src, "\r\n")
	if !bytes.HasPrefix(s, fence) {
		return map[string]any{}, nil, src, nil
	}
	rest := s[len(fence):]
	end := bytes.Index(rest, append([]byte("\n"), fence...))
	if end < 0 {
		return nil, nil, nil, fmt.Errorf("unterminated frontmatter")
	}
	raw := rest[:end]
	body := rest[end+len(fence)+1:]

	var meta map[string]any
	if err := yaml.Unmarshal(raw, &meta); err != nil {
		return nil, nil, nil, fmt.Errorf("frontmatter: %w", err)
	}
	return meta, raw, body, nil
}
```

`Page.Meta` = `meta`; `Page.Frontmatter` = `raw`; `Unmarshal[T](p, &v)` is
`yaml.Unmarshal(p.Frontmatter, v)` so the engine can decode its own
`Frontmatter` struct (and an ordered infobox) with strict field names.

## Markdown pipeline

The loader builds one `goldmark.Markdown` from `Markdown` config. Docs-opinion
extensions (wikilinks, callouts) arrive via `Markdown.Extensions` — `content`
never imports the engine.

```go
package content

import (
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
)

type Markdown struct {
	GFM         bool // tables, strikethrough, task lists, autolinks (default true)
	Footnotes   bool // default true
	DefinitionList bool
	Typographer bool // smart quotes/dashes (default true)
	Linkify     bool // bare URLs → links
	Highlight   bool // chroma, class-based
	Unsafe      bool // pass raw HTML through
	Extensions  []goldmark.Extender // caller-supplied (wikilinks, callouts, …)
}

func (m Markdown) build() goldmark.Markdown {
	popts := []parser.Option{parser.WithAutoHeadingID(), parser.WithAttribute()}
	ropts := []renderer.Option{}
	if m.Unsafe {
		ropts = append(ropts, html.WithUnsafe())
	}

	var exts []goldmark.Extender
	if m.GFM || m.Typographer || m.Linkify || m.Footnotes || m.DefinitionList {
		// goldmark's extension.* are individually composable; add selectively:
		if m.GFM { exts = append(exts, extension.GFM) }
		if m.Footnotes { exts = append(exts, extension.Footnote) }
		if m.DefinitionList { exts = append(exts, extension.DefinitionList) }
		if m.Typographer { exts = append(exts, extension.Typographer) }
		if m.Linkify { exts = append(exts, extension.Linkify) }
	}
	if m.Highlight {
		exts = append(exts, highlighting.NewHighlighting(
			highlighting.WithStyle("github"),
			highlighting.WithFormatOptions(chromahtml.WithClasses(true)),
		))
	}
	exts = append(exts, m.Extensions...) // wikilinks, callouts, mermaid, …

	return goldmark.New(
		goldmark.WithParserOptions(popts...),
		goldmark.WithRendererOptions(ropts...),
		goldmark.WithExtensions(exts...),
	)
}
```

**Why class-based highlighting**: `WithClasses(true)` emits `class="chroma …"`
instead of inline styles, so the theme's CSS owns colors. The `prism.css` /
chroma stylesheet ships with the theme, not `content`.

## Render pass

Parse once, reuse the AST for HTML + TOC + plaintext (no double parse):

```go
func renderPage(md goldmark.Markdown, p *Page) error {
	src := p.body // the post-frontmatter bytes
	pc := parser.NewContext()
	doc := md.Parser().Parse(text.NewReader(src), parser.WithContext(pc))

	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, src, doc); err != nil {
		return fmt.Errorf("render %s: %w", p.Path, err)
	}
	p.HTML = template.HTML(buf.String())
	p.TOC = collectTOC(doc, src)
	p.PlainText = collectText(doc, src)
	return nil
}
```

### TOC

`parser.WithAutoHeadingID()` assigns each `*ast.Heading` an `id` attribute that
matches the rendered HTML — read it back so the TOC anchors line up.

```go
func collectTOC(doc ast.Node, src []byte) []Heading {
	var out []Heading
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering { return ast.WalkContinue, nil }
		h, ok := n.(*ast.Heading)
		if !ok { return ast.WalkContinue, nil }
		id, _ := h.AttributeString("id")
		out = append(out, Heading{
			Level: h.Level,
			ID:    string(id.([]byte)), // empty if auto-ID disabled
			Text:  nodeText(n, src),
		})
		return ast.WalkSkipChildren, nil
	})
	return out
}
```

### Plaintext (for search / MCP)

```go
func collectText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering { return ast.WalkContinue, nil }
		switch t := n.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))
			if t.SoftLineBreak() || t.HardLineBreak() { b.WriteByte('\n') }
		case *ast.String:
			b.Write(t.Value)
		case *ast.CodeSpan:
			b.WriteByte(' '); b.Write(nodeText(n, src)); b.WriteByte(' ')
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(b.String())
}
```

`nodeText` collects child `*ast.Text` (+`*ast.String`) for headings/code spans.

## Slug derivation

```go
func defaultSlug(p string) string {
	p = strings.TrimSuffix(p, path.Ext(p)) // "entries/foo.md" → "entries/foo"
	p = strings.ToLower(strings.ReplaceAll(p, " ", "-"))
	return "/" + strings.Trim(p, "/")
}
```

The engine may override via `Loader.Slug` to strip section prefixes or to map
provider IDs (`gusto.md` → `/integrations/gusto`).

## Scan + Render + Load

```go
func (l *Loader) Scan(ctx context.Context) ([]Page, error) {
	md := l.Mark.build() // stored for Render
	var pages []Page
	err := fs.WalkDir(l.Source, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil { return err }
		if d.IsDir() || path.Ext(p) != ".md" { return nil }
		if l.Include != nil && !l.Include(p) { return nil }
		raw, err := fs.ReadFile(l.Source, p)
		if err != nil { return err }
		meta, fmRaw, body, err := splitFrontmatter(raw)
		if err != nil { return fmt.Errorf("%s: %w", p, err) }
		slug := l.Slug(p); if l.Slug == nil { slug = defaultSlug(p) }
		pages = append(pages, Page{
			Path: p, Slug: slug, Meta: meta, Frontmatter: fmRaw, body: body,
		})
		return nil
	})
	sort.Slice(pages, func(i, j int) bool { return pages[i].Slug < pages[j].Slug })
	return pages, err
}

func (l *Loader) Render(ctx context.Context, pages []Page) ([]Page, error) {
	for i := range pages {
		if err := renderPage(l.md, &pages[i]); err != nil { return nil, err }
	}
	return pages, nil
}

func (l *Loader) Load(ctx context.Context) ([]Page, error) {
	pages, err := l.Scan(ctx)
	if err != nil { return nil, err }
	return l.Render(ctx, pages)
}
```

## Engine-side wikilink extension (via `Markdown.Extensions`)

The chicken-and-egg is solved by the caller seeding the resolver from `Scan`
results before `Render`. `content` stays agnostic; the extender holds a pointer
the engine fills in:

```go
// engine: wikilink package
resolver := wikilink.NewResolver()          // title/alias/slug-tail → slug
ld := content.Loader{
	Source: contentFS,
	Mark: content.Markdown{
		Extensions: []goldmark.Extender{wikilink.New(resolver)},
	},
}
pages, _ := ld.Scan(ctx)
resolver.Index(pages)                        // build lookups from Meta (title/aliases)
pages, _ = ld.Render(ctx, pages)             // [[…]] now resolve
```

The `wikilink.Extender` is a `goldmark.Extender` returning a parser inline
(`[[Target|display]]` → link node) + renderer that asks `resolver` for the slug,
emitting `<a class="wikilink">` on hit and `<span class="wikilink--missing">` on
miss (recording the literal for the engine's dead-link index). Callouts
(`> [!NOTE]`) are a sibling `goldmark.Extender` passed the same way.

## Tests (per hex conventions)

- Fixtures as real `.md` files under `testdata/`, embedded via `//go:embed`.
- `TestLoader_behaviourItGuarantees` — no frontmatter, unterminated fence,
  empty body, unicode, duplicate slug, TOC id/text, plaintext of a code span.
