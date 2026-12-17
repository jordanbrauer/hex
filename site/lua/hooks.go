package lua

import (
	"fmt"
	"time"

	glua "github.com/yuin/gopher-lua"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/conv"
	"github.com/jordanbrauer/hex/site/hooks"
)

// callFilter invokes one Lua filter under a protected call plus a last-resort
// recover: push the value and its context, expect (value, err) back, and
// translate the result into the hook's Go value. The returned error slot accepts
// raw strings and structured Lua error tables through the canonical conversion
// seam. The context is read-only by convention; only the value threads.
func callFilter(L *glua.LState, name string, fn *glua.LFunction, value, ctx any) (result any, err error) {
	source := "site.filter " + name

	err = hexlua.Protect(source, func() error {
		valueLua, convErr := valueToLua(L, name, value)
		if convErr != nil {
			return convErr
		}

		ctxLua, convErr := contextToLua(L, name, ctx)
		if convErr != nil {
			return convErr
		}

		if callErr := hexlua.CallProtected(L, fn, 2, source, valueLua, ctxLua); callErr != nil {
			return callErr
		}

		reported := L.Get(-1)
		ret := L.Get(-2)
		L.Pop(2)

		if reported != glua.LNil {
			return hexlua.ErrorFromLua(reported)
		}

		converted, convErr := valueFromLua(name, ret, value)
		if convErr != nil {
			return convErr
		}

		result = converted

		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

// callAction invokes one Lua action under a protected call plus a last-resort
// recover: push the context, ignore the result. A Lua error is returned to the
// registry, which logs it and keeps going.
func callAction(L *glua.LState, name string, fn *glua.LFunction, ctx any) error {
	source := "site.action " + name

	return hexlua.Protect(source, func() error {
		ctxLua, convErr := contextToLua(L, name, ctx)
		if convErr != nil {
			return convErr
		}

		return hexlua.CallProtected(L, fn, 0, source, ctxLua)
	})
}

// valueToLua converts a hook's Go value into the Lua value its callback
// receives. Shapes follow decision-14's documented tables; nothing is
// reflected from Go structs.
func valueToLua(L *glua.LState, name string, value any) (glua.LValue, error) {
	switch name {
	case hooks.EntryInclude:
		return boolToLua(name, value)
	case hooks.MarkdownSource, hooks.MarkdownHTML, hooks.PagePlainText:
		return stringToLua(name, value)
	case hooks.PageTOC:
		items, ok := value.([]hooks.TOCItem)
		if !ok {
			return nil, valueTypeError(name, value, "table of toc_item")
		}

		return tocToLua(L, items), nil
	case hooks.SiteEntries:
		slugs, ok := value.([]string)
		if !ok {
			return nil, valueTypeError(name, value, "table of string")
		}

		return stringListToLua(L, slugs), nil
	case hooks.EntryFrontmatter:
		meta, ok := value.(hooks.Frontmatter)
		if !ok {
			return nil, valueTypeError(name, value, "frontmatter table")
		}

		return frontmatterToLua(L, meta)
	case hooks.EntryFinalized:
		page, ok := value.(hooks.Page)
		if !ok {
			return nil, valueTypeError(name, value, "page table")
		}

		return pageToLua(L, page)
	case hooks.SearchDocument:
		doc, ok := value.(hooks.Document)
		if !ok {
			return nil, valueTypeError(name, value, "document table")
		}

		return documentToLua(L, doc)
	}

	return nil, fmt.Errorf("hooks: %q has no Lua value shape", name)
}

// valueFromLua converts a filter callback's return value back into the hook's
// Go value. Record-shaped values (frontmatter, page, document) merge onto the
// incoming value: a key the script left alone keeps its current value, while
// scalar and list values are replaced outright.
func valueFromLua(name string, ret glua.LValue, base any) (any, error) {
	switch name {
	case hooks.EntryInclude:
		b, ok := ret.(glua.LBool)
		if !ok {
			return nil, returnTypeError(name, ret, "boolean")
		}

		return bool(b), nil
	case hooks.MarkdownSource, hooks.MarkdownHTML, hooks.PagePlainText:
		s, ok := ret.(glua.LString)
		if !ok {
			return nil, returnTypeError(name, ret, "string")
		}

		return string(s), nil
	case hooks.PageTOC:
		return tocFromLua(ret)
	case hooks.SiteEntries:
		return stringListFromLua(ret)
	case hooks.EntryFrontmatter:
		meta, ok := base.(hooks.Frontmatter)
		if !ok {
			return nil, valueTypeError(name, base, "frontmatter table")
		}

		if err := frontmatterFromLua(ret, &meta); err != nil {
			return nil, err
		}

		return meta, nil
	case hooks.EntryFinalized:
		page, ok := base.(hooks.Page)
		if !ok {
			return nil, valueTypeError(name, base, "page table")
		}

		if err := pageFromLua(ret, &page); err != nil {
			return nil, err
		}

		return page, nil
	case hooks.SearchDocument:
		doc, ok := base.(hooks.Document)
		if !ok {
			return nil, valueTypeError(name, base, "document table")
		}

		if err := documentFromLua(ret, &doc); err != nil {
			return nil, err
		}

		return doc, nil
	}

	return nil, fmt.Errorf("hooks: %q has no Lua value shape", name)
}

// contextToLua converts a hook context into its documented Lua table.
func contextToLua(L *glua.LState, name string, ctx any) (glua.LValue, error) {
	switch c := ctx.(type) {
	case hooks.PageContext:
		return pageContextToLua(L, name, c)
	case hooks.SiteContext:
		return siteContextToLua(L, c)
	}

	return nil, fmt.Errorf("hooks: %s has no Lua context shape for %T", name, ctx)
}

// ownsHTML, ownsPlainText and ownsTOC report whether a hook owns one of the
// page's rendered artifacts, so the context table only carries them where
// decision-14 says they exist.
func ownsHTML(name string) bool {
	return name == hooks.MarkdownHTML || name == hooks.PageRendered
}

func ownsPlainText(name string) bool {
	return name == hooks.PagePlainText || name == hooks.PageRendered
}

func ownsTOC(name string) bool {
	return name == hooks.PageTOC || name == hooks.PageRendered
}

// pageContextToLua builds the page context table: the page record plus the
// rendered artifacts the hook owns.
func pageContextToLua(L *glua.LState, name string, ctx hooks.PageContext) (*glua.LTable, error) {
	table, err := pageToLua(L, ctx.Page)
	if err != nil {
		return nil, err
	}

	if ownsHTML(name) {
		table.RawSetString("html", glua.LString(ctx.HTML))
	}

	if ownsPlainText(name) {
		table.RawSetString("plaintext", glua.LString(ctx.PlainText))
	}

	if ownsTOC(name) {
		table.RawSetString("toc", tocToLua(L, ctx.TOC))
	}

	return table, nil
}

// siteContextToLua builds the site context table: info plus one summary per
// published page (decision-14). Sections stay a Go-side detail.
func siteContextToLua(L *glua.LState, ctx hooks.SiteContext) (*glua.LTable, error) {
	info := L.NewTable()
	info.RawSetString("title", glua.LString(ctx.Info.Title))
	info.RawSetString("description", glua.LString(ctx.Info.Description))
	info.RawSetString("github_url", glua.LString(ctx.Info.GitHubURL))

	entries := L.NewTable()

	for _, e := range ctx.Entries {
		entry := L.NewTable()
		entry.RawSetString("slug", glua.LString(e.Slug))
		entry.RawSetString("title", glua.LString(e.Title))
		entry.RawSetString("summary", glua.LString(e.Summary))

		entries.Append(entry)
	}

	table := L.NewTable()
	table.RawSetString("info", info)
	table.RawSetString("entries", entries)

	return table, nil
}

// pageToLua builds the page record: identity, section, meta and flags.
func pageToLua(L *glua.LState, page hooks.Page) (*glua.LTable, error) {
	section := L.NewTable()
	section.RawSetString("name", glua.LString(page.Section.Name))
	section.RawSetString("prefix", glua.LString(page.Section.Prefix))
	section.RawSetString("title", glua.LString(page.Section.Title))

	meta, err := metaToLua(L, page.Meta)
	if err != nil {
		return nil, err
	}

	flags := L.NewTable()
	flags.RawSetString("draft", glua.LBool(page.Flags.Draft))

	table := L.NewTable()
	table.RawSetString("slug", glua.LString(page.Slug))
	table.RawSetString("title", glua.LString(page.Title))
	table.RawSetString("summary", glua.LString(page.Summary))
	table.RawSetString("source_path", glua.LString(page.SourcePath))
	table.RawSetString("section", section)
	table.RawSetString("meta", meta)
	table.RawSetString("flags", flags)

	return table, nil
}

// pageFromLua merges a filter's returned page table onto the incoming page.
// slug, title, summary, meta and flags are read; source_path and section stay
// scan-owned. A changed slug is still returned, so site.Build's own check
// fails the build rather than silently orphaning links.
func pageFromLua(ret glua.LValue, page *hooks.Page) error {
	table, err := tableOf(ret, "page")
	if err != nil {
		return err
	}

	for _, field := range []struct {
		key  string
		dest *string
	}{
		{"slug", &page.Slug},
		{"title", &page.Title},
		{"summary", &page.Summary},
	} {
		if err := readString(table, field.key, field.dest); err != nil {
			return err
		}
	}

	if meta, ok, err := optionalTable(table, "meta", "page"); err != nil {
		return err
	} else if ok {
		if err := metaFromLua(meta, &page.Meta); err != nil {
			return err
		}
	}

	if flags, ok, err := optionalTable(table, "flags", "page"); err != nil {
		return err
	} else if ok {
		if err := readBool(flags, "draft", &page.Flags.Draft); err != nil {
			return err
		}
	}

	return nil
}

// frontmatterToLua builds the entry.frontmatter value: the full decoded meta.
func frontmatterToLua(L *glua.LState, meta hooks.Frontmatter) (*glua.LTable, error) {
	table, err := metaToLua(L, meta)
	if err != nil {
		return nil, err
	}

	table.RawSetString("title", glua.LString(meta.Title))
	table.RawSetString("summary", glua.LString(meta.Summary))

	return table, nil
}

// frontmatterFromLua merges a returned frontmatter table onto the incoming
// value.
func frontmatterFromLua(ret glua.LValue, meta *hooks.Frontmatter) error {
	table, err := tableOf(ret, "frontmatter")
	if err != nil {
		return err
	}

	if err := readString(table, "title", &meta.Title); err != nil {
		return err
	}

	if err := readString(table, "summary", &meta.Summary); err != nil {
		return err
	}

	return metaFromLua(table, meta)
}

// metaToLua builds the page_meta record: the frontmatter minus title and
// summary, which live on the page record.
func metaToLua(L *glua.LState, meta hooks.Frontmatter) (*glua.LTable, error) {
	table := L.NewTable()
	table.RawSetString("tags", stringListToLua(L, meta.Tags))
	table.RawSetString("aliases", stringListToLua(L, meta.Aliases))
	table.RawSetString("redirect_from", stringListToLua(L, meta.RedirectFrom))
	table.RawSetString("owner", glua.LString(meta.Owner))
	table.RawSetString("verified_until", glua.LString(formatTime(meta.VerifiedUntil)))

	infobox := L.NewTable()

	for _, field := range meta.Infobox {
		item := L.NewTable()
		item.RawSetString("key", glua.LString(field.Key))

		value, err := conv.ToLua(L, field.Value)
		if err != nil {
			return nil, fmt.Errorf("infobox field %q: %w", field.Key, err)
		}

		item.RawSetString("value", value)
		infobox.Append(item)
	}

	table.RawSetString("infobox", infobox)

	extra := L.NewTable()

	if len(meta.Extra) > 0 {
		value, err := conv.ToLua(L, meta.Extra)
		if err != nil {
			return nil, fmt.Errorf("extra frontmatter: %w", err)
		}

		if converted, ok := value.(*glua.LTable); ok {
			extra = converted
		}
	}

	table.RawSetString("extra", extra)

	return table, nil
}

// metaFromLua merges a returned meta table onto the incoming frontmatter.
func metaFromLua(table *glua.LTable, meta *hooks.Frontmatter) error {
	if tags, ok, err := optionalTable(table, "tags", "meta"); err != nil {
		return err
	} else if ok {
		values, err := stringListFromTable(tags, "tags")
		if err != nil {
			return err
		}

		meta.Tags = values
	}

	if aliases, ok, err := optionalTable(table, "aliases", "meta"); err != nil {
		return err
	} else if ok {
		values, err := stringListFromTable(aliases, "aliases")
		if err != nil {
			return err
		}

		meta.Aliases = values
	}

	if redirectFrom, ok, err := optionalTable(table, "redirect_from", "meta"); err != nil {
		return err
	} else if ok {
		values, err := stringListFromTable(redirectFrom, "redirect_from")
		if err != nil {
			return err
		}

		meta.RedirectFrom = values
	}

	if err := readString(table, "owner", &meta.Owner); err != nil {
		return err
	}

	if err := readTime(table, "verified_until", &meta.VerifiedUntil); err != nil {
		return err
	}

	if infobox, ok, err := optionalTable(table, "infobox", "meta"); err != nil {
		return err
	} else if ok {
		fields, err := infoboxFromTable(infobox)
		if err != nil {
			return err
		}

		meta.Infobox = fields
	}

	if extra := table.RawGetString("extra"); extra != glua.LNil {
		value, err := conv.ToGo(extra)
		if err != nil {
			return fmt.Errorf("extra: %w", err)
		}

		fields, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("extra: want table, got %T", value)
		}

		meta.Extra = fields
	}

	return nil
}

// infoboxFromTable reads an array of infobox_field tables.
func infoboxFromTable(table *glua.LTable) ([]hooks.Field, error) {
	fields := make([]hooks.Field, 0, table.Len())

	for i := 1; i <= table.Len(); i++ {
		item, ok := table.RawGetInt(i).(*glua.LTable)
		if !ok {
			return nil, fmt.Errorf("infobox[%d]: want table, got %s", i, table.RawGetInt(i).Type())
		}

		var field hooks.Field

		if err := readString(item, "key", &field.Key); err != nil {
			return nil, fmt.Errorf("infobox[%d]: %w", i, err)
		}

		if value := item.RawGetString("value"); value != glua.LNil {
			decoded, err := conv.ToGo(value)
			if err != nil {
				return nil, fmt.Errorf("infobox[%d] value: %w", i, err)
			}

			field.Value = decoded
		}

		fields = append(fields, field)
	}

	return fields, nil
}

// documentToLua builds the search.document value.
func documentToLua(L *glua.LState, doc hooks.Document) (*glua.LTable, error) {
	fields, err := conv.ToLua(L, doc.Fields)
	if err != nil {
		return nil, fmt.Errorf("document fields: %w", err)
	}

	table := L.NewTable()
	table.RawSetString("id", glua.LString(doc.ID))
	table.RawSetString("fields", fields)

	return table, nil
}

// documentFromLua merges a returned document table onto the incoming value.
func documentFromLua(ret glua.LValue, doc *hooks.Document) error {
	table, err := tableOf(ret, "document")
	if err != nil {
		return err
	}

	if err := readString(table, "id", &doc.ID); err != nil {
		return err
	}

	if fields := table.RawGetString("fields"); fields != glua.LNil {
		value, err := conv.ToGo(fields)
		if err != nil {
			return fmt.Errorf("fields: %w", err)
		}

		decoded, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("fields: want table, got %T", value)
		}

		merged := make(map[string]string, len(decoded))

		for key, v := range doc.Fields {
			merged[key] = v
		}

		for key, v := range decoded {
			s, ok := v.(string)
			if !ok {
				return fmt.Errorf("fields[%q]: want string, got %T", key, v)
			}

			merged[key] = s
		}

		doc.Fields = merged
	}

	return nil
}

// tocToLua builds an array of toc_item tables.
func tocToLua(L *glua.LState, items []hooks.TOCItem) *glua.LTable {
	table := L.NewTable()

	for _, item := range items {
		entry := L.NewTable()
		entry.RawSetString("level", glua.LNumber(item.Level))
		entry.RawSetString("id", glua.LString(item.ID))
		entry.RawSetString("text", glua.LString(item.Text))

		table.Append(entry)
	}

	return table
}

// tocFromLua reads a returned array of toc_item tables.
func tocFromLua(ret glua.LValue) ([]hooks.TOCItem, error) {
	table, err := tableOf(ret, "toc")
	if err != nil {
		return nil, err
	}

	items := make([]hooks.TOCItem, 0, table.Len())

	for i := 1; i <= table.Len(); i++ {
		value := table.RawGetInt(i)

		entry, ok := value.(*glua.LTable)
		if !ok {
			return nil, fmt.Errorf("toc[%d]: want table, got %s", i, value.Type())
		}

		level := entry.RawGetString("level")

		number, ok := level.(glua.LNumber)
		if !ok {
			return nil, fmt.Errorf("toc[%d].level: want integer, got %s", i, level.Type())
		}

		var item hooks.TOCItem

		item.Level = int(number)

		if err := readString(entry, "id", &item.ID); err != nil {
			return nil, fmt.Errorf("toc[%d]: %w", i, err)
		}

		if err := readString(entry, "text", &item.Text); err != nil {
			return nil, fmt.Errorf("toc[%d]: %w", i, err)
		}

		items = append(items, item)
	}

	return items, nil
}

// stringListToLua builds an array table of strings.
func stringListToLua(L *glua.LState, values []string) *glua.LTable {
	table := L.NewTable()

	for _, value := range values {
		table.Append(glua.LString(value))
	}

	return table
}

// stringListFromLua reads a returned array of strings.
func stringListFromLua(ret glua.LValue) ([]string, error) {
	table, err := tableOf(ret, "value")
	if err != nil {
		return nil, err
	}

	return stringListFromTable(table, "value")
}

// stringListFromTable reads an array table of strings, naming the field in
// errors.
func stringListFromTable(table *glua.LTable, what string) ([]string, error) {
	values := make([]string, 0, table.Len())

	for i := 1; i <= table.Len(); i++ {
		value := table.RawGetInt(i)

		s, ok := value.(glua.LString)
		if !ok {
			return nil, fmt.Errorf("%s[%d]: want string, got %s", what, i, value.Type())
		}

		values = append(values, string(s))
	}

	return values, nil
}

// formatTime renders a frontmatter timestamp as RFC 3339, or "" when unset.
func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	return t.UTC().Format(time.RFC3339)
}

// tableOf asserts an argument or return value is a table, naming what it is.
func tableOf(value glua.LValue, what string) (*glua.LTable, error) {
	table, ok := value.(*glua.LTable)
	if !ok {
		return nil, fmt.Errorf("%s: want table, got %s", what, value.Type())
	}

	return table, nil
}

// optionalTable reads an optional nested table field, reporting a wrong type
// instead of silently ignoring it.
func optionalTable(table *glua.LTable, key, what string) (*glua.LTable, bool, error) {
	value := table.RawGetString(key)
	if value == glua.LNil {
		return nil, false, nil
	}

	nested, ok := value.(*glua.LTable)
	if !ok {
		return nil, false, fmt.Errorf("%s.%s: want table, got %s", what, key, value.Type())
	}

	return nested, true, nil
}

// readString copies an optional string field, leaving dest alone when the key
// is absent and rejecting a wrong type.
func readString(table *glua.LTable, key string, dest *string) error {
	value := table.RawGetString(key)
	if value == glua.LNil {
		return nil
	}

	s, ok := value.(glua.LString)
	if !ok {
		return fmt.Errorf("%s: want string, got %s", key, value.Type())
	}

	*dest = string(s)

	return nil
}

// readBool copies an optional boolean field.
func readBool(table *glua.LTable, key string, dest *bool) error {
	value := table.RawGetString(key)
	if value == glua.LNil {
		return nil
	}

	b, ok := value.(glua.LBool)
	if !ok {
		return fmt.Errorf("%s: want boolean, got %s", key, value.Type())
	}

	*dest = bool(b)

	return nil
}

// readTime copies an optional RFC 3339 timestamp field; "" clears it.
func readTime(table *glua.LTable, key string, dest *time.Time) error {
	value := table.RawGetString(key)
	if value == glua.LNil {
		return nil
	}

	s, ok := value.(glua.LString)
	if !ok {
		return fmt.Errorf("%s: want string (RFC 3339), got %s", key, value.Type())
	}

	if s == "" {
		*dest = time.Time{}

		return nil
	}

	parsed, err := time.Parse(time.RFC3339, string(s))
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}

	*dest = parsed

	return nil
}

// boolToLua converts a boolean filter value.
func boolToLua(name string, value any) (glua.LValue, error) {
	b, ok := value.(bool)
	if !ok {
		return nil, valueTypeError(name, value, "boolean")
	}

	return glua.LBool(b), nil
}

// stringToLua converts a string filter value.
func stringToLua(name string, value any) (glua.LValue, error) {
	s, ok := value.(string)
	if !ok {
		return nil, valueTypeError(name, value, "string")
	}

	return glua.LString(s), nil
}

// valueTypeError describes a hook value the bridge cannot convert.
func valueTypeError(name string, value any, want string) error {
	return fmt.Errorf("hooks: %q value is %T, want %s", name, value, want)
}

// returnTypeError describes a filter return value of the wrong type.
func returnTypeError(name string, value glua.LValue, want string) error {
	return fmt.Errorf("hooks: %q filter returned %s, want %s", name, value.Type(), want)
}
