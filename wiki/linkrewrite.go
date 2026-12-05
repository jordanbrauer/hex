package wiki

import (
	"net/url"
	"path"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/jordanbrauer/hex/content"
)

// MDLinkRewrite returns the goldmark extension that resolves relative
// markdown links to page slugs. Authors naturally write
// [ADR-0007](0007-lua-runtime-only.md); served raw, that href 404s. This
// extension resolves each relative *.md target against the current page's
// source path and rewrites it to the target page's slug when one exists.
//
// links maps source paths ("adr/0007-lua-runtime-only.md") to slugs
// ("/adr/0007-lua-runtime-only"). Absolute URLs, root-relative links, and
// unknown targets are left untouched; fragments are preserved.
func MDLinkRewrite(links map[string]string) goldmark.Extender {
	return &mdLinkExtender{links: links}
}

type mdLinkExtender struct{ links map[string]string }

func (e *mdLinkExtender) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithASTTransformers(
		util.Prioritized(&mdLinkTransformer{links: e.links}, 100),
	))
}

type mdLinkTransformer struct{ links map[string]string }

func (t *mdLinkTransformer) Transform(doc *ast.Document, _ text.Reader, pc parser.Context) {
	page := content.PagePath(pc)
	if page == "" {
		return
	}

	baseDir := path.Dir(page)

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		link, ok := n.(*ast.Link)
		if !ok {
			return ast.WalkContinue, nil
		}

		dest := string(link.Destination)

		target, fragment := dest, ""
		if i := strings.IndexByte(dest, '#'); i >= 0 {
			target, fragment = dest[:i], dest[i:]
		}

		if !isRelativeMarkdown(target) {
			return ast.WalkContinue, nil
		}

		resolved := target
		if decoded, err := url.PathUnescape(target); err == nil {
			resolved = decoded
		}

		slug, ok := t.links[path.Clean(path.Join(baseDir, resolved))]
		if !ok {
			return ast.WalkContinue, nil
		}

		link.Destination = []byte(slug + fragment)

		return ast.WalkContinue, nil
	})
}

// isRelativeMarkdown reports whether target is a relative .md path (not an
// absolute URL, protocol-relative URL, or root-relative link).
func isRelativeMarkdown(target string) bool {
	if target == "" || strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
		return false
	}

	if strings.Contains(target, "://") {
		return false
	}

	return strings.HasSuffix(strings.ToLower(target), ".md")
}
