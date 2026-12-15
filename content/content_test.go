package content_test

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/jordanbrauer/hex/content"
)

//go:embed testdata
var testdataFS embed.FS

func sub(t *testing.T, dir string) fs.FS {
	t.Helper()

	s, err := fs.Sub(testdataFS, "testdata/"+dir)
	if err != nil {
		t.Fatalf("sub testdata/%s: %v", dir, err)
	}

	return s
}

func load(t *testing.T, l content.Loader) []content.Page {
	t.Helper()

	pages, err := l.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	return pages
}

func byPath(t *testing.T, pages []content.Page, path string) content.Page {
	t.Helper()

	for _, p := range pages {
		if p.Path == path {
			return p
		}
	}

	t.Fatalf("page %s not loaded", path)

	return content.Page{}
}

func TestLoader_loadsFrontmatterBodyAndSlug(t *testing.T) {
	pages := load(t, content.Loader{Source: sub(t, "site")})

	p := byPath(t, pages, "entries/getting-started.md")

	if p.Slug != "/entries/getting-started" {
		t.Errorf("Slug = %q, want /entries/getting-started", p.Slug)
	}

	if p.Meta["title"] != "Getting Started" {
		t.Errorf("Meta[title] = %v, want Getting Started", p.Meta["title"])
	}

	if !strings.Contains(string(p.HTML), "<strong>hex</strong>") {
		t.Errorf("HTML missing rendered bold: %.80q", p.HTML)
	}

	if len(p.Frontmatter) == 0 {
		t.Error("raw Frontmatter bytes not retained")
	}
}

func TestLoader_filesWithoutFrontmatterLoadWithEmptyMeta(t *testing.T) {
	pages := load(t, content.Loader{Source: sub(t, "site")})

	p := byPath(t, pages, "no-frontmatter.md")

	if len(p.Meta) != 0 {
		t.Errorf("Meta = %v, want empty", p.Meta)
	}

	if p.Frontmatter != nil {
		t.Errorf("Frontmatter = %q, want nil", p.Frontmatter)
	}

	if !strings.Contains(string(p.HTML), "Just a body") {
		t.Errorf("HTML = %.60q, want the whole file as body", p.HTML)
	}
}

func TestLoader_spacesInFilenamesBecomeHyphenatedSlugs(t *testing.T) {
	pages := load(t, content.Loader{Source: sub(t, "site")})

	p := byPath(t, pages, "guides/Advanced Usage.md")

	if p.Slug != "/guides/advanced-usage" {
		t.Errorf("Slug = %q, want /guides/advanced-usage", p.Slug)
	}
}

func TestLoader_scanDefersRenderingUntilRender(t *testing.T) {
	ld := content.Loader{Source: sub(t, "site")}

	pages, err := ld.Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}

	for _, p := range pages {
		if p.HTML != "" || p.PlainText != "" || p.TOC != nil {
			t.Errorf("Scan rendered %s (HTML/PlainText/TOC set), want frontmatter only", p.Path)
		}

		if p.Meta == nil {
			t.Errorf("Scan left %s without parsed Meta", p.Path)
		}
	}

	rendered, err := ld.Render(context.Background(), pages)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	p := byPath(t, rendered, "entries/getting-started.md")
	if p.HTML == "" || p.PlainText == "" || len(p.TOC) == 0 {
		t.Errorf("Render left page incomplete: HTML=%d bytes, PlainText=%d bytes, TOC=%d",
			len(p.HTML), len(p.PlainText), len(p.TOC))
	}
}

func TestLoader_renderBeforeScanIsAnError(t *testing.T) {
	ld := content.Loader{Source: sub(t, "site")}

	if _, err := ld.Render(context.Background(), nil); err == nil {
		t.Error("Render before Scan = nil error, want rejection")
	}
}

func TestLoader_tocIDsMatchRenderedAnchors(t *testing.T) {
	pages := load(t, content.Loader{Source: sub(t, "site")})

	p := byPath(t, pages, "entries/getting-started.md")

	if len(p.TOC) != 2 {
		t.Fatalf("TOC = %v, want 2 headings", p.TOC)
	}

	if p.TOC[0].Level != 1 || p.TOC[0].Text != "Getting Started" || p.TOC[0].ID != "getting-started" {
		t.Errorf("TOC[0] = %+v, want level 1 'Getting Started' id getting-started", p.TOC[0])
	}

	if p.TOC[1].Level != 2 || p.TOC[1].ID != "prerequisites" {
		t.Errorf("TOC[1] = %+v, want level 2 id prerequisites", p.TOC[1])
	}

	// The TOC anchor must exist verbatim in the rendered HTML.
	if !strings.Contains(string(p.HTML), `id="prerequisites"`) {
		t.Errorf("rendered HTML missing TOC anchor: %.200q", p.HTML)
	}
}

func TestLoader_plainTextStripsMarkupButKeepsCode(t *testing.T) {
	pages := load(t, content.Loader{Source: sub(t, "site")})

	p := byPath(t, pages, "guides/Advanced Usage.md")

	if strings.Contains(p.PlainText, "#") || strings.Contains(p.PlainText, "`") {
		t.Errorf("PlainText contains markup: %q", p.PlainText)
	}

	for _, want := range []string{"Advanced Usage", "stdout", "jq", "fmt.Println"} {
		if !strings.Contains(p.PlainText, want) {
			t.Errorf("PlainText %q missing %q", p.PlainText, want)
		}
	}
}

func TestLoader_includeFiltersPaths(t *testing.T) {
	pages := load(t, content.Loader{
		Source:  sub(t, "site"),
		Include: func(p string) bool { return strings.HasPrefix(p, "entries/") },
	})

	if len(pages) != 1 || pages[0].Path != "entries/getting-started.md" {
		t.Errorf("pages = %v, want only entries/getting-started.md", pages)
	}
}

func TestLoader_customSlugDerivation(t *testing.T) {
	pages := load(t, content.Loader{
		Source: sub(t, "site"),
		Slug:   func(p string) string { return "/x/" + strings.TrimSuffix(p, ".md") },
	})

	p := byPath(t, pages, "entries/getting-started.md")
	if p.Slug != "/x/entries/getting-started" {
		t.Errorf("Slug = %q, want custom derivation", p.Slug)
	}
}

func TestLoader_duplicateSlugsAreAnError(t *testing.T) {
	ld := content.Loader{
		Source: sub(t, "site"),
		Slug:   func(string) string { return "/same" },
	}

	_, err := ld.Scan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "duplicate slug") {
		t.Fatalf("Scan with colliding slugs = %v, want duplicate-slug error", err)
	}
}

func TestLoader_strictFrontmatterErrorsNameTheFile(t *testing.T) {
	for _, dir := range []string{"badfm", "badyaml", "badshape"} {
		t.Run(dir, func(t *testing.T) {
			ld := content.Loader{Source: sub(t, dir)}

			_, err := ld.Scan(context.Background())
			if err == nil || !strings.Contains(err.Error(), "broken.md") {
				t.Fatalf("Scan with malformed frontmatter = %v, want error naming broken.md", err)
			}
		})
	}
}

func TestLoader_missingSourceIsAnError(t *testing.T) {
	ld := content.Loader{}

	if _, err := ld.Scan(context.Background()); err == nil {
		t.Error("Scan with nil Source = nil error, want rejection")
	}
}

func TestUnmarshal_decodesTypedFrontmatter(t *testing.T) {
	pages := load(t, content.Loader{Source: sub(t, "site")})

	var fm struct {
		Title  string   `yaml:"title"`
		Tags   []string `yaml:"tags"`
		Weight int      `yaml:"weight"`
	}

	if err := content.Unmarshal(byPath(t, pages, "entries/getting-started.md"), &fm); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if fm.Title != "Getting Started" || fm.Weight != 1 || len(fm.Tags) != 2 {
		t.Errorf("decoded = %+v, want title/tags/weight from frontmatter", fm)
	}
}

func TestUnmarshal_noFrontmatterLeavesZeroValue(t *testing.T) {
	pages := load(t, content.Loader{Source: sub(t, "site")})

	var out struct{ Title string }
	if err := content.Unmarshal(byPath(t, pages, "no-frontmatter.md"), &out); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if out.Title != "" {
		t.Errorf("Title = %q, want zero value for frontmatter-less page", out.Title)
	}
}

// countingExtender proves caller-supplied goldmark extensions run inside
// the loader's pipeline — the seam the docs engine's wikilinks use.
type countingExtender struct{ saw *int }

func (e countingExtender) Extend(md goldmark.Markdown) {
	md.Parser().AddOptions(parser.WithASTTransformers(util.Prioritized(countTransformer(e), 1000)))
}

type countTransformer struct{ saw *int }

func (t countTransformer) Transform(root *ast.Document, r text.Reader, pc parser.Context) {
	*t.saw++
}

func TestLoader_callerSuppliedExtensionsParticipate(t *testing.T) {
	saw := 0

	pages := load(t, content.Loader{
		Source: sub(t, "site"),
		Mark: content.Markdown{
			Extensions: []goldmark.Extender{countingExtender{saw: &saw}},
		},
	})

	if saw != len(pages) {
		t.Errorf("extension transformer ran %d times for %d pages, want once per render", saw, len(pages))
	}
}

func TestLoader_bodyTransformRewritesMarkdownBeforeParse(t *testing.T) {
	ld := content.Loader{Source: sub(t, "site")}

	ld.BodyTransform = func(p content.Page, body []byte) ([]byte, error) {
		if p.Path != "entries/getting-started.md" {
			return body, nil
		}

		return []byte(strings.ReplaceAll(string(body), "Welcome", "Howdy")), nil
	}

	pages := load(t, ld)
	p := byPath(t, pages, "entries/getting-started.md")

	// A parse-time rewrite reaches every derived artifact, not just the
	// source string.
	if !strings.Contains(string(p.HTML), "Howdy") || strings.Contains(string(p.HTML), "Welcome") {
		t.Errorf("HTML not rendered from the transformed body: %.200q", p.HTML)
	}

	if !strings.Contains(p.PlainText, "Howdy") {
		t.Errorf("PlainText not derived from the transformed body: %.200q", p.PlainText)
	}
}

func TestLoader_bodyTransformErrorNamesThePage(t *testing.T) {
	boom := errors.New("boom")

	ld := content.Loader{Source: sub(t, "site")}
	ld.BodyTransform = func(content.Page, []byte) ([]byte, error) { return nil, boom }

	_, err := ld.Load(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("Load error = %v, want the transform error", err)
	}

	if !strings.Contains(err.Error(), "transform") {
		t.Errorf("Load error = %v, want the transform step named", err)
	}
}

func TestLoader_renderInlineUnwrapsParagraph(t *testing.T) {
	ld := content.Loader{Source: sub(t, "site"), Mark: content.Markdown{Linkify: true}}

	if _, err := ld.Scan(context.Background()); err != nil {
		t.Fatalf("Scan: %v", err)
	}

	html, err := ld.RenderInline("see **bold** and https://example.com")
	if err != nil {
		t.Fatalf("RenderInline: %v", err)
	}

	if strings.HasPrefix(string(html), "<p>") || strings.HasSuffix(string(html), "</p>") {
		t.Errorf("RenderInline kept the paragraph wrapper: %q", html)
	}

	for _, want := range []string{"<strong>bold</strong>", `<a href="https://example.com">`} {
		if !strings.Contains(string(html), want) {
			t.Errorf("RenderInline = %q, want it to contain %q", html, want)
		}
	}
}

// pathRecordingExtender records the page path content.PagePath returns
// during each render.
type pathRecordingExtender struct{ seen *[]string }

func (e pathRecordingExtender) Extend(md goldmark.Markdown) {
	md.Parser().AddOptions(parser.WithASTTransformers(util.Prioritized(
		pathRecordingTransformer(e), 100,
	)))
}

type pathRecordingTransformer struct{ seen *[]string }

func (t pathRecordingTransformer) Transform(_ *ast.Document, _ text.Reader, pc parser.Context) {
	*t.seen = append(*t.seen, content.PagePath(pc))
}

func TestLoader_renderExposesThePagePathToExtensions(t *testing.T) {
	var seen []string

	pages := load(t, content.Loader{
		Source: sub(t, "site"),
		Mark: content.Markdown{
			Extensions: []goldmark.Extender{pathRecordingExtender{seen: &seen}},
		},
	})

	if len(seen) != len(pages) {
		t.Fatalf("PagePath seen %d times for %d pages", len(seen), len(pages))
	}

	have := map[string]bool{}
	for _, p := range seen {
		have[p] = true
	}

	if !have["entries/getting-started.md"] || !have["no-frontmatter.md"] {
		t.Errorf("PagePath values = %v, want the fixture paths", seen)
	}
}
