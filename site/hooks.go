package site

import "github.com/jordanbrauer/hex/site/hooks"

// hookSection converts a domain section into its hook-side view.
func hookSection(s Section) hooks.Section {
	return hooks.Section{Name: s.Name, Prefix: s.Prefix, Title: s.Title}
}

// hookFrontmatter converts decoded frontmatter into the value an
// entry.frontmatter filter receives. Alias and tag slices are copied so a
// filter cannot mutate the entry's slices by side effect; Extra is shared with
// the entry (read-only by convention). Returning a replacement remains the
// supported way to change meta.
func hookFrontmatter(m Frontmatter) hooks.Frontmatter {
	out := hooks.Frontmatter{
		Title:         m.Title,
		Summary:       m.Summary,
		Aliases:       append([]string(nil), m.Aliases...),
		RedirectFrom:  append([]string(nil), m.RedirectFrom...),
		Tags:          append([]string(nil), m.Tags...),
		Owner:         m.Owner,
		VerifiedUntil: m.VerifiedUntil,
		Extra:         m.Extra,
	}

	if len(m.Infobox) > 0 {
		out.Infobox = make([]hooks.Field, len(m.Infobox))
		for i, kv := range m.Infobox {
			out.Infobox[i] = hooks.Field{Key: kv.Key, Value: kv.Value}
		}
	}

	return out
}

// frontmatterFromHook converts a filter's replacement value back into the
// domain type.
func frontmatterFromHook(m hooks.Frontmatter) Frontmatter {
	out := Frontmatter{
		Title:         m.Title,
		Summary:       m.Summary,
		Aliases:       m.Aliases,
		RedirectFrom:  m.RedirectFrom,
		Tags:          m.Tags,
		Owner:         m.Owner,
		VerifiedUntil: m.VerifiedUntil,
		Extra:         m.Extra,
	}

	if len(m.Infobox) > 0 {
		out.Infobox = make([]KV, len(m.Infobox))
		for i, f := range m.Infobox {
			out.Infobox[i] = KV{Key: f.Key, Value: f.Value}
		}
	}

	return out
}

// hookFlags derives the page-state flags from frontmatter.
func hookFlags(m Frontmatter) hooks.Flags {
	draft, _ := m.Extra["draft"].(bool)

	return hooks.Flags{Draft: draft}
}

// flagsFromHook converts a finalized hook's flags back into the domain type.
func flagsFromHook(f hooks.Flags) Flags {
	return Flags{Draft: f.Draft}
}

// flagsToHook converts domain flags into their hook-side view.
func flagsToHook(f Flags) hooks.Flags {
	return hooks.Flags{Draft: f.Draft}
}

// flagsFor derives the domain flags from frontmatter.
func flagsFor(m Frontmatter) Flags {
	return flagsFromHook(hookFlags(m))
}

// hookTOC converts the domain outline into its hook-side view.
func hookTOC(items []TOCItem) []hooks.TOCItem {
	if len(items) == 0 {
		return nil
	}

	out := make([]hooks.TOCItem, len(items))

	for i, item := range items {
		out[i] = hooks.TOCItem{Level: item.Level, ID: item.ID, Text: item.Text}
	}

	return out
}

// tocFromHook converts a page.toc filter's replacement back into the domain
// outline.
func tocFromHook(items []hooks.TOCItem) []TOCItem {
	if len(items) == 0 {
		return nil
	}

	out := make([]TOCItem, len(items))

	for i, item := range items {
		out[i] = TOCItem{Level: item.Level, ID: item.ID, Text: item.Text}
	}

	return out
}

// hookPage converts an entry's identity into the hook-side page value.
func hookPage(e *Entry) hooks.Page {
	return hooks.Page{
		Slug:       e.Slug,
		Title:      e.Title,
		Summary:    e.Summary,
		SourcePath: e.SourcePath,
		Section:    hookSection(e.Section),
		Meta:       hookFrontmatter(e.Meta),
		Flags:      flagsToHook(e.Flags),
	}
}

// hookPageContext builds the context for one page-scoped hook.
func hookPageContext(e *Entry) hooks.PageContext {
	return hooks.PageContext{Page: hookPage(e)}
}

// hookSiteContext builds the site-scoped context from the corpus at a
// particular point in the build.
func hookSiteContext(info SiteInfo, sections []Section, entries []*Entry) hooks.SiteContext {
	ctx := hooks.SiteContext{
		Info: hooks.SiteInfo{
			Title:       info.Title,
			Description: info.Description,
			GitHubURL:   info.GitHubURL,
		},
	}

	if len(sections) > 0 {
		ctx.Sections = make([]hooks.Section, len(sections))
		for i, s := range sections {
			ctx.Sections[i] = hookSection(s)
		}
	}

	if len(entries) > 0 {
		ctx.Entries = make([]hooks.EntrySummary, len(entries))
		for i, e := range entries {
			ctx.Entries[i] = hooks.EntrySummary{Slug: e.Slug, Title: e.Title, Summary: e.Summary}
		}
	}

	return ctx
}

// HookContext returns the site-scoped hook context: branding, sections, and
// one summary per published entry in the site's published order. Site
// providers use it when invoking lifecycle actions (serve.started,
// site.reloaded); app code may use it to drive custom hooks through the same
// registry.
func (s *Site) HookContext() hooks.SiteContext {
	return hookSiteContext(s.info, s.sections, s.entries)
}
