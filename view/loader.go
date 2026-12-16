package view

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Loader reads markdown pages from an fs.FS. The zero value is unusable;
// Source is required.
type Loader struct {
	// Source is the filesystem the content tree lives in — typically an
	// embed.FS or os.DirFS supplied by the consumer. Required.
	Source fs.FS

	// Include filters which paths load. Nil means every .md file in Source.
	// It is a plain path predicate — view has no section concept; grouping is
	// the caller's opinion.
	Include func(path string) bool

	// Slug derives a page's slug from its path. Nil uses defaultSlug (path
	// minus extension, lowercased, spaces to hyphens, "/"-rooted).
	Slug func(path string) string

	// Mark configures the markdown pipeline. The zero value is a minimal,
	// safe CommonMark pipeline; DefaultMarkdown returns the settled hex
	// defaults.
	Mark Markdown

	// BodyTransform, when set, rewrites a page's post-frontmatter markdown
	// before Render parses it. It runs once per page per Render call;
	// returning an error aborts the render. Nil leaves bodies untouched.
	// Pipeline hooks (markdown.source) plug in here.
	BodyTransform func(p Page, body []byte) ([]byte, error)

	// HTMLTransform, when set, filters a page's rendered HTML after the
	// shared goldmark render (including Markdown.Extensions). It runs after
	// BodyTransform and before TOCTransform/PlainTextTransform, so the three
	// artifacts stay independent. Returning an error aborts the render. Nil
	// leaves HTML untouched.
	HTMLTransform func(p Page, html template.HTML) (template.HTML, error)

	// TOCTransform, when set, filters a page's extracted outline after the
	// shared goldmark render. It is independent of HTMLTransform and
	// PlainTextTransform. Returning an error aborts the render. Nil leaves
	// the outline untouched.
	TOCTransform func(p Page, toc []Heading) ([]Heading, error)

	// PlainTextTransform, when set, filters a page's extracted plaintext
	// after the shared goldmark render. It is independent of HTMLTransform
	// and TOCTransform. Returning an error aborts the render. Nil leaves the
	// text untouched.
	PlainTextTransform func(p Page, text string) (string, error)

	// Finalize, when set, runs once per page after the artifact transforms
	// and may replace the page before Rendered observes it. Returning an
	// error aborts the render. Nil leaves the rendered page unchanged.
	Finalize func(p Page) (Page, error)

	// Rendered, when set, observes each finalized page. It runs after
	// Finalize (and therefore after all source/artifact transforms) and
	// returning an error aborts the render. Nil skips the observation stage.
	Rendered func(p Page) error

	md goldmark.Markdown // built lazily by Scan, reused by Render
}

// Scan walks Source and returns one Page per included .md file with
// frontmatter parsed but bodies unrendered (HTML, PlainText, and TOC are empty;
// the post-frontmatter markdown is retained internally for Render). Pages are
// sorted by slug, and duplicate slugs are an error.
//
// Use the Scan → build resolver → Render sequence when rendering needs a
// cross-file index (e.g. wikilinks resolving against every title).
func (l *Loader) Scan(ctx context.Context) ([]Page, error) {
	if l.Source == nil {
		return nil, fmt.Errorf("view: Loader.Source is required")
	}

	l.md = l.Mark.Build()

	var pages []Page

	err := fs.WalkDir(l.Source, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || !strings.HasSuffix(strings.ToLower(p), ".md") {
			return nil
		}

		if l.Include != nil && !l.Include(p) {
			return nil
		}

		if err := ctx.Err(); err != nil {
			return err
		}

		raw, err := fs.ReadFile(l.Source, p)
		if err != nil {
			return fmt.Errorf("view: read %s: %w", p, err)
		}

		meta, fmRaw, body, err := ParseFrontmatter(raw)
		if err != nil {
			return fmt.Errorf("view: %s: %w", p, err)
		}

		slug := defaultSlug(p)
		if l.Slug != nil {
			slug = l.Slug(p)
		}

		page := Page{
			Path:        p,
			Slug:        slug,
			Meta:        meta,
			Frontmatter: fmRaw,
			body:        body,
		}

		if info, err := d.Info(); err == nil {
			page.Modified = info.ModTime()
		}

		pages = append(pages, page)

		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(pages, func(i, j int) bool { return pages[i].Slug < pages[j].Slug })

	seen := make(map[string]string, len(pages))
	for _, p := range pages {
		if first, dup := seen[p.Slug]; dup {
			return nil, fmt.Errorf("view: duplicate slug %q (%s and %s)", p.Slug, first, p.Path)
		}

		seen[p.Slug] = p.Path
	}

	return pages, nil
}

// Render fills HTML, PlainText, and TOC on pages previously returned by Scan.
// Rendering between Scan and Render is the caller's window to seed cross-file
// context into its goldmark extensions.
func (l *Loader) Render(ctx context.Context, pages []Page) ([]Page, error) {
	if l.md == nil {
		return nil, fmt.Errorf("view: Render called before Scan")
	}

	for i := range pages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		if err := l.renderPageWithTransforms(&pages[i]); err != nil {
			return nil, err
		}
	}

	return pages, nil
}

// renderPageWithTransforms runs the body, render, artifact, and finalize
// stages for one page in order.
func (l *Loader) renderPageWithTransforms(p *Page) error {
	if l.BodyTransform != nil {
		body, err := l.BodyTransform(*p, p.body)
		if err != nil {
			return fmt.Errorf("view: transform %s: %w", p.Path, err)
		}

		p.body = body
	}

	if err := renderPage(l.md, p); err != nil {
		return err
	}

	if err := l.applyArtifactTransforms(p); err != nil {
		return err
	}

	return l.finishPage(p)
}

// applyArtifactTransforms filters the rendered HTML, TOC, and plaintext in
// that order.
func (l *Loader) applyArtifactTransforms(p *Page) error {
	if l.HTMLTransform != nil {
		html, err := l.HTMLTransform(*p, p.HTML)
		if err != nil {
			return fmt.Errorf("view: transform html %s: %w", p.Path, err)
		}

		p.HTML = html
	}

	if l.TOCTransform != nil {
		toc, err := l.TOCTransform(*p, p.TOC)
		if err != nil {
			return fmt.Errorf("view: transform toc %s: %w", p.Path, err)
		}

		p.TOC = toc
	}

	if l.PlainTextTransform != nil {
		text, err := l.PlainTextTransform(*p, p.PlainText)
		if err != nil {
			return fmt.Errorf("view: transform plaintext %s: %w", p.Path, err)
		}

		p.PlainText = text
	}

	return nil
}

// finishPage runs the finalize and observation hooks for one page.
func (l *Loader) finishPage(p *Page) error {
	if l.Finalize != nil {
		finalized, err := l.Finalize(*p)
		if err != nil {
			return fmt.Errorf("view: finalize %s: %w", p.Path, err)
		}

		*p = finalized
	}

	if l.Rendered != nil {
		if err := l.Rendered(*p); err != nil {
			return fmt.Errorf("view: rendered %s: %w", p.Path, err)
		}
	}

	return nil
}

// Load is Scan followed by Render — the one-shot convenience for content that
// needs no cross-file render context.
func (l *Loader) Load(ctx context.Context) ([]Page, error) {
	pages, err := l.Scan(ctx)
	if err != nil {
		return nil, err
	}

	return l.Render(ctx, pages)
}

// RenderInline renders a snippet of markdown (typically a frontmatter value
// such as an infobox entry) through the loader's pipeline and returns the HTML
// with the surrounding paragraph wrapper removed. Call it after Scan, which
// builds the pipeline.
func (l *Loader) RenderInline(source string) (template.HTML, error) {
	if l.md == nil {
		return "", fmt.Errorf("view: RenderInline called before Scan")
	}

	src := []byte(source)
	doc := l.md.Parser().Parse(text.NewReader(src))

	var buf bytes.Buffer
	if err := l.md.Renderer().Render(&buf, src, doc); err != nil {
		return "", fmt.Errorf("view: render inline: %w", err)
	}

	out := strings.TrimSpace(buf.String())
	out = strings.TrimSuffix(strings.TrimPrefix(out, "<p>"), "</p>")

	return template.HTML(out), nil //nolint:gosec // G203: rendered markdown is author-supplied content, escaped unless Markdown.Unsafe is set
}

// ContextPath is the parser.Context key under which Render stores the current
// page's source path. Extensions that need per-page context (for example
// rewriting relative links) read it with PagePath.
var ContextPath = parser.NewContextKey()

// PagePath returns the source path of the page currently being rendered from a
// parser context, or "" outside a page render.
func PagePath(pc parser.Context) string {
	v, ok := pc.Get(ContextPath).(string)
	if !ok {
		return ""
	}

	return v
}

// renderPage parses the page body once and derives HTML, TOC, and plaintext
// from the single AST.
func renderPage(md goldmark.Markdown, p *Page) error {
	html, toc, plain, err := renderMarkdownBody(md, p.Path, p.body)
	if err != nil {
		return err
	}

	p.HTML = html
	p.TOC = toc
	p.PlainText = plain

	return nil
}

// renderMarkdownBody parses body once and derives HTML, TOC, and plaintext
// from the single AST. pagePath is exposed to extensions via PagePath.
func renderMarkdownBody(md goldmark.Markdown, pagePath string, body []byte) (template.HTML, []Heading, string, error) {
	pc := parser.NewContext()
	pc.Set(ContextPath, pagePath)

	doc := md.Parser().Parse(text.NewReader(body), parser.WithContext(pc))

	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, body, doc); err != nil {
		return "", nil, "", fmt.Errorf("view: render %s: %w", pagePath, err)
	}

	return template.HTML(buf.String()), collectTOC(doc, body), collectText(doc, body), nil //nolint:gosec // G203: rendered markdown is author-supplied content, escaped unless Markdown.Unsafe is set
}

// collectTOC walks the AST for headings. Auto-heading-IDs are assigned at
// parse time, so the IDs read here match the rendered HTML anchors.
func collectTOC(doc ast.Node, src []byte) []Heading {
	var out []Heading

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		h, ok := n.(*ast.Heading)
		if !ok {
			return ast.WalkContinue, nil
		}

		var id string
		if attr, ok := h.AttributeString("id"); ok {
			if b, ok := attr.([]byte); ok {
				id = string(b)
			}
		}

		out = append(out, Heading{Level: h.Level, ID: id, Text: nodeText(h, src)})

		return ast.WalkSkipChildren, nil
	})

	return out
}

// collectText extracts the body as plain text for search indexing and content
// tools: text segments (with line breaks preserved), string nodes, code spans,
// and code block lines. Block boundaries become newlines so words from
// adjacent blocks don't fuse.
func collectText(doc ast.Node, src []byte) string {
	var b strings.Builder

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			switch n.(type) {
			case *ast.Heading, *ast.Paragraph, *ast.ListItem:
				b.WriteByte('\n')
			}

			return ast.WalkContinue, nil
		}

		switch t := n.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))

			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte('\n')
			}

		case *ast.String:
			b.Write(t.Value)

		case *ast.CodeSpan:
			b.WriteByte(' ')
			b.WriteString(nodeText(n, src))
			b.WriteByte(' ')

			return ast.WalkSkipChildren, nil

		case *ast.FencedCodeBlock:
			writeBlockLines(&b, t, src)

			return ast.WalkSkipChildren, nil

		case *ast.CodeBlock:
			writeBlockLines(&b, t, src)

			return ast.WalkSkipChildren, nil
		}

		return ast.WalkContinue, nil
	})

	return strings.TrimSpace(b.String())
}

// writeBlockLines appends a code block's raw lines. Code blocks store their
// content as line segments, not child text nodes.
func writeBlockLines(b *strings.Builder, n ast.Node, src []byte) {
	b.WriteByte('\n')

	lines := n.Lines()
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		b.Write(seg.Value(src))
	}

	b.WriteByte('\n')
}

// nodeText concatenates the text of a node's children (headings, code spans).
func nodeText(n ast.Node, src []byte) string {
	var b strings.Builder

	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		switch t := c.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))
		case *ast.String:
			b.Write(t.Value)
		}

		return ast.WalkContinue, nil
	})

	return b.String()
}

// defaultSlug derives a slug from a content path: extension stripped,
// lowercased, spaces to hyphens, rooted with "/".
// "entries/Getting Started.md" → "/entries/getting-started".
func defaultSlug(p string) string {
	p = strings.TrimSuffix(p, path.Ext(p))
	p = strings.ToLower(strings.ReplaceAll(p, " ", "-"))

	return "/" + strings.Trim(p, "/")
}
