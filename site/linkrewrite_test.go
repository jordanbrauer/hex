package site_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/site"
)

func TestMDLinkRewrite_resolvesRelativeMarkdownLinksToSlugs(t *testing.T) {
	site, err := site.Build(context.Background(), site.Options{Source: sub(t, "links")})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	defer func() { _ = site.Close() }()

	html := string(site.Entry("/guides/linking").HTML)

	cases := map[string]string{
		"sibling":        `href="/guides/markdown-target"`,
		"fragment":       `href="/guides/markdown-target#details"`,
		"up-and-over":    `href="/entries/entry"`,
		"url-encoded":    `href="/guides/space-name"`,
		"unknown stays":  `href="nope.md"`,
		"absolute stays": `href="https://example.com/x.md"`,
		"root stays":     `href="/guides/markdown-target.md"`,
		"route stays":    `href="/stats"`,
	}

	for name, want := range cases {
		if !strings.Contains(html, want) {
			t.Errorf("%s: HTML missing %q: %.600q", name, want, html)
		}
	}
}
