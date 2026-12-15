package view_test

import (
	"context"
	"embed"
	"errors"
	"html/template"
	"io/fs"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/view"
)

//go:embed testdata-bad
var badFS embed.FS

// subFS roots fsys at dir under testdata.
func subFS(t *testing.T, fsys fs.FS, dir string) fs.FS {
	t.Helper()

	s, err := fs.Sub(fsys, dir)
	if err != nil {
		t.Fatalf("sub %s: %v", dir, err)
	}

	return s
}

func loaderFS(t *testing.T) fs.FS {
	t.Helper()

	return subFS(t, testFS, "testdata/loader")
}

func loadPages(t *testing.T, l view.Loader) []view.Page {
	t.Helper()

	pages, err := l.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	return pages
}

func pageByPath(t *testing.T, pages []view.Page, path string) view.Page {
	t.Helper()

	for _, p := range pages {
		if p.Path == path {
			return p
		}
	}

	t.Fatalf("page %s not loaded", path)

	return view.Page{}
}

func TestLoader_loadsFrontmatterBodyAndSlug(t *testing.T) {
	pages := loadPages(t, view.Loader{Source: loaderFS(t), Mark: view.DefaultMarkdown()})

	p := pageByPath(t, pages, "guide.md")

	if p.Slug != "/guide" {
		t.Errorf("Slug = %q, want /guide", p.Slug)
	}

	if p.Meta["title"] != "Guide" {
		t.Errorf("Meta[title] = %v, want Guide", p.Meta["title"])
	}

	if len(p.Frontmatter) == 0 {
		t.Error("raw Frontmatter bytes not retained")
	}

	if !strings.Contains(string(p.HTML), "<strong>bold</strong>") {
		t.Errorf("HTML missing rendered bold: %.80q", p.HTML)
	}
}

func TestLoader_filesWithoutFrontmatterLoadWithEmptyMeta(t *testing.T) {
	pages := loadPages(t, view.Loader{Source: loaderFS(t), Mark: view.DefaultMarkdown()})

	for _, name := range []string{"plain.md", "dashes-in-body.md"} {
		p := pageByPath(t, pages, name)

		if len(p.Meta) != 0 {
			t.Errorf("%s Meta = %v, want empty", name, p.Meta)
		}

		if p.Frontmatter != nil {
			t.Errorf("%s Frontmatter = %q, want nil", name, p.Frontmatter)
		}
	}

	if !strings.Contains(string(pageByPath(t, pages, "plain.md").HTML), "Just a body") {
		t.Error("plain.md body missing")
	}

	if !strings.Contains(string(pageByPath(t, pages, "dashes-in-body.md").HTML), "Dashes in Body") {
		t.Error("dashes-in-body.md heading missing")
	}
}

func TestLoader_frontmatterMayFollowLeadingBlankLines(t *testing.T) {
	pages := loadPages(t, view.Loader{Source: loaderFS(t)})

	p := pageByPath(t, pages, "leading-blank.md")

	if p.Meta["title"] != "Leading Blank" {
		t.Errorf("Meta[title] = %v, want Leading Blank", p.Meta["title"])
	}

	if strings.Contains(string(p.HTML), "title:") {
		t.Errorf("frontmatter leaked into HTML: %.120q", p.HTML)
	}
}

func TestLoader_emptyFrontmatterIsAnEmptyMapping(t *testing.T) {
	pages := loadPages(t, view.Loader{Source: loaderFS(t)})

	p := pageByPath(t, pages, "empty-fm.md")

	if len(p.Meta) != 0 {
		t.Errorf("Meta = %v, want empty", p.Meta)
	}

	if !strings.Contains(string(p.HTML), "Empty Frontmatter") {
		t.Errorf("HTML missing body: %.120q", p.HTML)
	}
}

func TestLoader_spacesInFilenamesBecomeHyphenatedSlugs(t *testing.T) {
	pages := loadPages(t, view.Loader{Source: loaderFS(t)})

	p := pageByPath(t, pages, "guides/Advanced Usage.md")

	if p.Slug != "/guides/advanced-usage" {
		t.Errorf("Slug = %q, want /guides/advanced-usage", p.Slug)
	}
}

func TestLoader_scanDefersRenderingUntilRender(t *testing.T) {
	ld := view.Loader{Source: loaderFS(t), Mark: view.DefaultMarkdown()}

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

	p := pageByPath(t, rendered, "guide.md")
	if p.HTML == "" || p.PlainText == "" || len(p.TOC) == 0 {
		t.Errorf("Render left page incomplete: HTML=%d bytes, PlainText=%d bytes, TOC=%d",
			len(p.HTML), len(p.PlainText), len(p.TOC))
	}
}

func TestLoader_renderBeforeScanIsAnError(t *testing.T) {
	ld := view.Loader{Source: loaderFS(t)}

	if _, err := ld.Render(context.Background(), nil); err == nil {
		t.Error("Render before Scan = nil error, want rejection")
	}
}

func TestLoader_tocMatchesRenderedAnchorsAndPlainText(t *testing.T) {
	pages := loadPages(t, view.Loader{Source: loaderFS(t), Mark: view.DefaultMarkdown()})

	p := pageByPath(t, pages, "guide.md")

	if len(p.TOC) != 2 {
		t.Fatalf("TOC = %v, want 2 headings", p.TOC)
	}

	if p.TOC[0].Level != 1 || p.TOC[0].Text != "Guide Heading" || p.TOC[0].ID != "guide-heading" {
		t.Errorf("TOC[0] = %+v, want level 1 Guide Heading id guide-heading", p.TOC[0])
	}

	if p.TOC[1].Level != 2 || p.TOC[1].Text != "Setup" || p.TOC[1].ID != "setup" {
		t.Errorf("TOC[1] = %+v, want level 2 Setup id setup", p.TOC[1])
	}

	if !strings.Contains(string(p.HTML), `id="setup"`) {
		t.Errorf("rendered HTML missing TOC anchor: %.200q", p.HTML)
	}

	if strings.Contains(p.PlainText, "#") || strings.Contains(p.PlainText, "`") {
		t.Errorf("PlainText contains markup: %q", p.PlainText)
	}

	for _, want := range []string{"Guide Heading", "bold", "fmt.Println"} {
		if !strings.Contains(p.PlainText, want) {
			t.Errorf("PlainText %q missing %q", p.PlainText, want)
		}
	}
}

func TestLoader_includeFiltersPaths(t *testing.T) {
	pages := loadPages(t, view.Loader{
		Source:  loaderFS(t),
		Include: func(p string) bool { return strings.HasPrefix(p, "guides/") },
	})

	if len(pages) != 1 || pages[0].Path != "guides/Advanced Usage.md" {
		t.Errorf("pages = %v, want only guides/Advanced Usage.md", pages)
	}
}

func TestLoader_customSlugDerivation(t *testing.T) {
	pages := loadPages(t, view.Loader{
		Source: loaderFS(t),
		Slug:   func(p string) string { return "/x/" + strings.TrimSuffix(p, ".md") },
	})

	p := pageByPath(t, pages, "guide.md")
	if p.Slug != "/x/guide" {
		t.Errorf("Slug = %q, want custom derivation", p.Slug)
	}
}

func TestLoader_duplicateSlugsAreAnError(t *testing.T) {
	ld := view.Loader{
		Source: loaderFS(t),
		Slug:   func(string) string { return "/same" },
	}

	_, err := ld.Scan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "duplicate slug") {
		t.Fatalf("Scan with colliding slugs = %v, want duplicate-slug error", err)
	}
}

func TestLoader_strictFrontmatterErrorsNameTheFile(t *testing.T) {
	for _, dir := range []string{"unterminated", "invalid-yaml", "non-mapping"} {
		t.Run(dir, func(t *testing.T) {
			ld := view.Loader{Source: subFS(t, badFS, "testdata-bad/"+dir)}

			_, err := ld.Scan(context.Background())
			if err == nil {
				t.Fatal("Scan = nil error, want frontmatter error")
			}

			if !strings.Contains(err.Error(), "broken.md") {
				t.Errorf("error = %v, want it to name broken.md", err)
			}
		})
	}
}

func TestLoader_missingSourceIsAnError(t *testing.T) {
	ld := view.Loader{}

	if _, err := ld.Scan(context.Background()); err == nil {
		t.Error("Scan with nil Source = nil error, want rejection")
	}
}

func TestLoader_bodyTransformRewritesEveryArtifactAndNamesErrors(t *testing.T) {
	ld := view.Loader{Source: loaderFS(t), Mark: view.DefaultMarkdown()}

	ld.BodyTransform = func(p view.Page, body []byte) ([]byte, error) {
		if p.Path != "guide.md" {
			return body, nil
		}

		return []byte(strings.ReplaceAll(string(body), "Intro", "Howdy")), nil
	}

	p := pageByPath(t, loadPages(t, ld), "guide.md")

	if !strings.Contains(string(p.HTML), "Howdy") || strings.Contains(string(p.HTML), "Intro") {
		t.Errorf("HTML not rendered from the transformed body: %.200q", p.HTML)
	}

	if !strings.Contains(p.PlainText, "Howdy") {
		t.Errorf("PlainText not derived from the transformed body: %.200q", p.PlainText)
	}

	boom := errors.New("boom")
	ld.BodyTransform = func(view.Page, []byte) ([]byte, error) { return nil, boom }

	_, err := ld.Load(context.Background())
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "transform") {
		t.Fatalf("Load error = %v, want wrapped transform error", err)
	}
}

func TestLoader_renderInlineUnwrapsParagraph(t *testing.T) {
	ld := view.Loader{Source: loaderFS(t), Mark: view.DefaultMarkdown()}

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

func TestLoader_defaultsMatchSettledMarkdownContract(t *testing.T) {
	pages := loadPages(t, view.Loader{Source: loaderFS(t), Mark: view.DefaultMarkdown()})
	html := string(pageByPath(t, pages, "defaults.md").HTML)

	for _, unexpected := range []string{
		"<dl>",
		"<script>alert(1)</script>",
		`id="custom"`,
	} {
		if strings.Contains(html, unexpected) {
			t.Errorf("defaults output unexpectedly contains %q:\n%s", unexpected, html)
		}
	}

	for _, want := range []string{
		"<table>",
		`<a href="https://example.com">`,
		"raw HTML omitted",
		`class="chroma"`,
		"footnote",
		"&ndash;",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("defaults output missing %q:\n%s", want, html)
		}
	}
}

func TestLoader_pageStagesRunInDocumentedOrderOverIndependentArtifacts(t *testing.T) {
	var events []string

	ld := view.Loader{
		Source:  loaderFS(t),
		Include: func(p string) bool { return p == "guide.md" },
		Mark:    view.DefaultMarkdown(),
	}

	ld.BodyTransform = func(p view.Page, body []byte) ([]byte, error) {
		events = append(events, "source:"+p.Path)

		return []byte(strings.ReplaceAll(string(body), "Intro", "Howdy")), nil
	}

	ld.HTMLTransform = func(p view.Page, html template.HTML) (template.HTML, error) {
		events = append(events, "html:"+p.Path)

		return html + "<!--html-stage-->", nil
	}

	ld.TOCTransform = func(p view.Page, toc []view.Heading) ([]view.Heading, error) {
		events = append(events, "toc:"+p.Path)

		for i := range toc {
			toc[i].Text = "H:" + toc[i].Text
		}

		return toc, nil
	}

	ld.PlainTextTransform = func(p view.Page, text string) (string, error) {
		events = append(events, "plaintext:"+p.Path)

		return text + " [plaintext-stage]", nil
	}

	ld.Finalize = func(p view.Page) (view.Page, error) {
		events = append(events, "finalize:"+p.Path)
		p.HTML += "<!--finalize-stage-->"
		p.Meta["stage"] = "finalized"

		return p, nil
	}

	ld.Rendered = func(p view.Page) error {
		events = append(events, "rendered:"+p.Path)

		if !strings.Contains(string(p.HTML), "<!--finalize-stage-->") || p.Meta["stage"] != "finalized" {
			t.Errorf("Rendered did not observe the finalized page: %+v", p)
		}

		return nil
	}

	p := pageByPath(t, loadPages(t, ld), "guide.md")

	wantEvents := []string{
		"source:guide.md",
		"html:guide.md",
		"toc:guide.md",
		"plaintext:guide.md",
		"finalize:guide.md",
		"rendered:guide.md",
	}

	if strings.Join(events, ",") != strings.Join(wantEvents, ",") {
		t.Errorf("stage order = %v, want %v", events, wantEvents)
	}

	html := string(p.HTML)
	for _, want := range []string{"Howdy", "<!--html-stage-->", "<!--finalize-stage-->"} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML missing %q: %.300q", want, html)
		}
	}

	if strings.Contains(html, "plaintext-stage") || strings.Contains(html, "H:") {
		t.Errorf("TOC/plaintext transforms leaked into HTML: %.300q", html)
	}

	if len(p.TOC) == 0 || !strings.HasPrefix(p.TOC[0].Text, "H:") {
		t.Errorf("TOC transform missing: %+v", p.TOC)
	}

	for _, want := range []string{"Howdy", "[plaintext-stage]"} {
		if !strings.Contains(p.PlainText, want) {
			t.Errorf("PlainText missing %q: %.300q", want, p.PlainText)
		}
	}

	if strings.Contains(p.PlainText, "html-stage") || strings.Contains(p.PlainText, "H:") {
		t.Errorf("HTML/TOC transforms leaked into plaintext: %.300q", p.PlainText)
	}
}

func TestLoader_pageStageErrorsAbortTheRenderAndNameTheStage(t *testing.T) {
	boom := errors.New("stage boom")

	cases := map[string]func(*view.Loader){
		"html": func(l *view.Loader) {
			l.HTMLTransform = func(view.Page, template.HTML) (template.HTML, error) { return "", boom }
		},
		"toc": func(l *view.Loader) {
			l.TOCTransform = func(view.Page, []view.Heading) ([]view.Heading, error) { return nil, boom }
		},
		"plaintext": func(l *view.Loader) {
			l.PlainTextTransform = func(view.Page, string) (string, error) { return "", boom }
		},
		"finalize": func(l *view.Loader) {
			l.Finalize = func(p view.Page) (view.Page, error) { return p, boom }
		},
		"rendered": func(l *view.Loader) {
			l.Rendered = func(view.Page) error { return boom }
		},
	}

	for stage, configure := range cases {
		t.Run(stage, func(t *testing.T) {
			ld := view.Loader{
				Source:  loaderFS(t),
				Include: func(p string) bool { return p == "guide.md" },
				Mark:    view.DefaultMarkdown(),
			}
			configure(&ld)

			_, err := ld.Load(context.Background())
			if !errors.Is(err, boom) {
				t.Fatalf("Load error = %v, want wrapped stage error", err)
			}

			for _, want := range []string{stage, "guide.md"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Load error = %v, want it to mention %q", err, want)
				}
			}
		})
	}
}
