// Package hooks is the site build pipeline's filter and action registry
// (decision-14).
//
// A filter transforms a value and returns its replacement; the engine invokes
// one at each documented point of site.Build (drop a page, rewrite markdown,
// revise rendered HTML, reorder the corpus, reshape a search document). An
// action observes a lifecycle point and returns nothing (build before/after,
// page rendered, serve started, site reloaded). Both live in one registry,
// carry dot-namespaced names from a fixed catalogue, and run in integer
// priority order — lowest first, ties broken by registration order.
//
// Consumers register from an app provider's Register, resolving the registry
// from the "site.hooks" binding. The site provider freezes the registry at
// Boot: registering afterwards is an error, and a site build only ever sees
// the hooks that existed when serving started.
//
// Hooks run at build and reload time, never per request. content-changing
// filters are strict: a filter error fails the build, and a filter that
// returns the wrong value type is reported against its hook name. Actions are
// tolerant: a failing action is logged and the remaining actions still run.
//
// Example, in an app provider's Register:
//
//	reg, err := container.Make[*hooks.Registry](app, "site.hooks")
//	if err != nil { return err }
//
//	err = hooks.AddFilter(reg, hooks.MarkdownHTML, hooks.DefaultPriority,
//	    func(html string, page hooks.PageContext) (string, error) {
//	        return strings.ReplaceAll(html, "TODO", `<span class="todo">TODO</span>`), nil
//	    })
package hooks

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync"

	hexlog "github.com/jordanbrauer/hex/log"
)

// Hook names from decision-14's v1 catalogue. Names are public API: the Lua
// bridge (site/lua) and the docs contract page use them verbatim.
const (
	// EntryInclude is the scan-phase filter deciding whether a page
	// publishes. Value: bool; context: PageContext.
	EntryInclude = "entry.include"

	// EntryFrontmatter is the frontmatter filter running before entries
	// exist. Value: Frontmatter; context: PageContext.
	EntryFrontmatter = "entry.frontmatter"

	// MarkdownSource filters a page body before goldmark parses it.
	// Value: string; context: PageContext.
	MarkdownSource = "markdown.source"

	// MarkdownHTML filters a page's rendered HTML after shortcodes ran.
	// Value: string; context: PageContext.
	MarkdownHTML = "markdown.html"

	// PageTOC filters a page's extracted outline. Value: []TOCItem;
	// context: PageContext.
	PageTOC = "page.toc"

	// PagePlainText filters a page's extracted plaintext. Value: string;
	// context: PageContext.
	PagePlainText = "page.plaintext"

	// EntryFinalized filters a page's title, summary, meta and flags
	// before indexes are built. Value: Page; context: PageContext.
	EntryFinalized = "entry.finalized"

	// SiteEntries filters the published slug order — reorder or suppress
	// pages before stats, lexicon and search. Value: []string; context:
	// SiteContext.
	SiteEntries = "site.entries"

	// SearchDocument filters one document handed to hex/search. Value:
	// Document; context: SiteContext.
	SearchDocument = "search.document"

	// BuildBefore is the action running before a build scans content.
	// Context: SiteContext.
	BuildBefore = "build.before"

	// BuildAfter is the action running once the site is assembled.
	// Context: SiteContext.
	BuildAfter = "build.after"

	// PageRendered is the per-page action running after a page's render
	// hooks and finalization. Context: PageContext.
	PageRendered = "page.rendered"

	// ServeStarted is the action running once the provider has built the
	// site and mounted its routes. Context: SiteContext.
	ServeStarted = "serve.started"

	// SiteReloaded is the action running after a rebuild swapped the
	// served snapshot. Context: SiteContext.
	SiteReloaded = "site.reloaded"
)

// DefaultPriority is the priority a hook runs at when its author has no
// opinion. Lower priorities run first.
const DefaultPriority = 10

// Kind distinguishes the two hook shapes: filters transform a value, actions
// perform a side effect.
type Kind int

const (
	// FilterKind identifies a value-transforming hook.
	FilterKind Kind = iota

	// ActionKind identifies a side-effect hook.
	ActionKind
)

// String renders the kind as the noun the catalogue and errors use
// ("filter", "action").
func (k Kind) String() string {
	if k == ActionKind {
		return "action"
	}

	return "filter"
}

// Hook describes one entry in the v1 catalogue.
type Hook struct {
	// Name is the dot-namespaced hook name.
	Name string

	// Kind is whether the hook is a filter or an action.
	Kind Kind
}

// Catalogue returns the v1 hook catalogue in documentation order: scan,
// frontmatter, render, finalize, site, index, then lifecycle. The slice is a
// fresh copy; mutating it does not affect the registry.
func Catalogue() []Hook {
	return []Hook{
		{Name: EntryInclude, Kind: FilterKind},
		{Name: EntryFrontmatter, Kind: FilterKind},
		{Name: MarkdownSource, Kind: FilterKind},
		{Name: MarkdownHTML, Kind: FilterKind},
		{Name: PageTOC, Kind: FilterKind},
		{Name: PagePlainText, Kind: FilterKind},
		{Name: EntryFinalized, Kind: FilterKind},
		{Name: SiteEntries, Kind: FilterKind},
		{Name: SearchDocument, Kind: FilterKind},
		{Name: BuildBefore, Kind: ActionKind},
		{Name: BuildAfter, Kind: ActionKind},
		{Name: PageRendered, Kind: ActionKind},
		{Name: ServeStarted, Kind: ActionKind},
		{Name: SiteReloaded, Kind: ActionKind},
	}
}

// Errors returned by registration and invocation.
var (
	// ErrFrozen reports a registration attempted after the registry
	// froze (which happens when site/provider boots). A build only ever
	// sees the hooks that existed when serving started.
	ErrFrozen = errors.New("hooks: registry is frozen")

	// ErrUnknownHook reports a registration against a name outside the
	// v1 catalogue. Catching the typo at registration keeps a hook from
	// silently never running.
	ErrUnknownHook = errors.New("hooks: unknown hook")

	// ErrWrongKind reports a filter registered as an action (or the
	// reverse).
	ErrWrongKind = errors.New("hooks: wrong hook kind")
)

// spec pins a catalogue entry's runtime types. AddFilter and AddAction use it
// to reject a wiring mistake at registration instead of at invocation.
type spec struct {
	value reflect.Type
	ctx   reflect.Type
}

// specs is the catalogue's type table, keyed by hook name.
var specs = map[string]spec{
	EntryInclude:     {value: reflect.TypeFor[bool](), ctx: reflect.TypeFor[PageContext]()},
	EntryFrontmatter: {value: reflect.TypeFor[Frontmatter](), ctx: reflect.TypeFor[PageContext]()},
	MarkdownSource:   {value: reflect.TypeFor[string](), ctx: reflect.TypeFor[PageContext]()},
	MarkdownHTML:     {value: reflect.TypeFor[string](), ctx: reflect.TypeFor[PageContext]()},
	PageTOC:          {value: reflect.TypeFor[[]TOCItem](), ctx: reflect.TypeFor[PageContext]()},
	PagePlainText:    {value: reflect.TypeFor[string](), ctx: reflect.TypeFor[PageContext]()},
	EntryFinalized:   {value: reflect.TypeFor[Page](), ctx: reflect.TypeFor[PageContext]()},
	SiteEntries:      {value: reflect.TypeFor[[]string](), ctx: reflect.TypeFor[SiteContext]()},
	SearchDocument:   {value: reflect.TypeFor[Document](), ctx: reflect.TypeFor[SiteContext]()},
	BuildBefore:      {ctx: reflect.TypeFor[SiteContext]()},
	BuildAfter:       {ctx: reflect.TypeFor[SiteContext]()},
	PageRendered:     {ctx: reflect.TypeFor[PageContext]()},
	ServeStarted:     {ctx: reflect.TypeFor[SiteContext]()},
	SiteReloaded:     {ctx: reflect.TypeFor[SiteContext]()},
}

// kinds is the catalogue's kind table, keyed by hook name.
var kinds = func() map[string]Kind {
	out := make(map[string]Kind, len(specs))

	for _, h := range Catalogue() {
		out[h.Name] = h.Kind
	}

	return out
}()

// ValueFunc is the dynamic filter shape: it transforms value using ctx and
// returns its replacement. It is what the Lua bridge and other dynamic
// registrants use; Go callers normally use the typed AddFilter.
type ValueFunc func(value, ctx any) (any, error)

// ActionFunc is the dynamic action shape: it observes ctx. Go callers
// normally use the typed AddAction.
type ActionFunc func(ctx any) error

// Registry holds the filters and actions of every registered hook, ordered by
// priority with registration order breaking ties. The zero value is an empty,
// writable registry; New is the conventional constructor.
type Registry struct {
	mu      sync.RWMutex
	frozen  bool
	filters map[string][]filterEntry
	actions map[string][]actionEntry
}

// filterEntry is one registered filter at its resolved position.
type filterEntry struct {
	priority int
	fn       ValueFunc
}

// actionEntry is one registered action at its resolved position.
type actionEntry struct {
	priority int
	fn       ActionFunc
}

// New returns an empty, writable registry.
func New() *Registry {
	return &Registry{
		filters: make(map[string][]filterEntry),
		actions: make(map[string][]actionEntry),
	}
}

// Clone returns an independent, writable copy of the registry with the same
// filters and actions in the same priority and registration order. The copy is
// never frozen, even when the receiver is frozen, so a profile reload can keep
// caller-supplied Go hooks while fresh scripts register into a new registry.
func (r *Registry) Clone() *Registry {
	if r == nil {
		return nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	out := &Registry{
		filters: make(map[string][]filterEntry, len(r.filters)),
		actions: make(map[string][]actionEntry, len(r.actions)),
	}

	for name, list := range r.filters {
		copyList := make([]filterEntry, len(list))
		copy(copyList, list)
		out.filters[name] = copyList
	}

	for name, list := range r.actions {
		copyList := make([]actionEntry, len(list))
		copy(copyList, list)
		out.actions[name] = copyList
	}

	return out
}

// RegisterFilter adds a dynamic filter for a catalogue hook. Lower priorities
// run first; equal priorities run in registration order.
func (r *Registry) RegisterFilter(name string, priority int, fn ValueFunc) error {
	if fn == nil {
		return fmt.Errorf("hooks: register filter %q: nil function", name)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.admit(name, FilterKind); err != nil {
		return err
	}

	if r.filters == nil {
		r.filters = make(map[string][]filterEntry)
	}

	list := r.filters[name]

	i := sort.Search(len(list), func(i int) bool { return list[i].priority > priority })
	list = append(list, filterEntry{})

	copy(list[i+1:], list[i:])

	list[i] = filterEntry{priority: priority, fn: fn}
	r.filters[name] = list

	return nil
}

// RegisterAction adds a dynamic action for a catalogue hook.
func (r *Registry) RegisterAction(name string, priority int, fn ActionFunc) error {
	if fn == nil {
		return fmt.Errorf("hooks: register action %q: nil function", name)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.admit(name, ActionKind); err != nil {
		return err
	}

	if r.actions == nil {
		r.actions = make(map[string][]actionEntry)
	}

	list := r.actions[name]

	i := sort.Search(len(list), func(i int) bool { return list[i].priority > priority })
	list = append(list, actionEntry{})

	copy(list[i+1:], list[i:])

	list[i] = actionEntry{priority: priority, fn: fn}
	r.actions[name] = list

	return nil
}

// admit validates one registration against the catalogue and the freeze. The
// caller holds the write lock.
func (r *Registry) admit(name string, kind Kind) error {
	if r.frozen {
		return fmt.Errorf("%w: cannot register %q", ErrFrozen, name)
	}

	want, ok := kinds[name]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownHook, name)
	}

	if want != kind {
		return fmt.Errorf("%w: %q accepts %s hooks only", ErrWrongKind, name, want)
	}

	return nil
}

// Freeze makes the registry immutable. It is idempotent, and site/provider
// calls it once at Boot so a build never observes a hook registered after
// serving started.
func (r *Registry) Freeze() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.frozen = true
}

// Frozen reports whether the registry has been frozen.
func (r *Registry) Frozen() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.frozen
}

// HasFilters reports whether any filter is registered for name. It is the
// empty-registry fast path: callers skip building a hook value and context
// when it returns false. A nil registry has no filters.
func (r *Registry) HasFilters(name string) bool {
	if r == nil {
		return false
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	return len(r.filters[name]) > 0
}

// HasActions reports whether any action is registered for name. A nil
// registry has no actions.
func (r *Registry) HasActions(name string) bool {
	if r == nil {
		return false
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	return len(r.actions[name]) > 0
}

// AddFilter registers a typed filter for a catalogue hook. The value and
// context types are checked against the catalogue at registration, so a
// mismatched hook and signature fail fast instead of never running.
func AddFilter[V, C any](r *Registry, name string, priority int, fn func(V, C) (V, error)) error {
	if err := checkTypes(name, FilterKind, reflect.TypeFor[V](), reflect.TypeFor[C]()); err != nil {
		return err
	}

	return r.RegisterFilter(name, priority, func(value, ctx any) (any, error) {
		v, err := cast[V](name, "value", value)
		if err != nil {
			return nil, err
		}

		c, err := cast[C](name, "context", ctx)
		if err != nil {
			return nil, err
		}

		return fn(v, c)
	})
}

// AddAction registers a typed action for a catalogue hook. The context type is
// checked against the catalogue at registration.
func AddAction[C any](r *Registry, name string, priority int, fn func(C) error) error {
	if err := checkTypes(name, ActionKind, nil, reflect.TypeFor[C]()); err != nil {
		return err
	}

	return r.RegisterAction(name, priority, func(ctx any) error {
		c, err := cast[C](name, "context", ctx)
		if err != nil {
			return err
		}

		return fn(c)
	})
}

// checkTypes validates a typed registration against the catalogue.
func checkTypes(name string, kind Kind, value, ctx reflect.Type) error {
	want, ok := kinds[name]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownHook, name)
	}

	if want != kind {
		return fmt.Errorf("%w: %q accepts %s hooks only", ErrWrongKind, name, want)
	}

	s := specs[name]

	if value != nil && s.value != nil && value != s.value {
		return fmt.Errorf("hooks: %q value is %s, want %s", name, value, s.value)
	}

	if s.ctx != nil && ctx != s.ctx {
		return fmt.Errorf("hooks: %q context is %s, want %s", name, ctx, s.ctx)
	}

	return nil
}

// cast type-asserts a dynamic hook argument, naming the hook and the argument
// it was expecting.
func cast[T any](hook, role string, v any) (T, error) {
	t, ok := v.(T)
	if ok {
		return t, nil
	}

	var zero T

	return zero, fmt.Errorf("hooks: %s %s is %T, want %s", hook, role, v, reflect.TypeFor[T]())
}

// Apply runs every filter registered for name in priority order, threading
// each filter's replacement into the next. Every filter receives ctx as given;
// only the value threads. It is strict: the first filter error aborts the
// chain, is wrapped with the hook name, and the original value is returned
// alongside it so a caller cannot publish a half-filtered value by accident. A
// nil registry, or one with no filter for name, returns the value unchanged
// without allocating.
func Apply[V any](r *Registry, name string, value V, ctx any) (V, error) {
	if r == nil {
		return value, nil
	}

	r.mu.RLock()
	list := r.filters[name]

	if len(list) == 0 {
		r.mu.RUnlock()

		return value, nil
	}

	chain := make([]filterEntry, len(list))
	copy(chain, list)
	r.mu.RUnlock()

	current := any(value)

	for _, f := range chain {
		next, err := f.fn(current, ctx)
		if err != nil {
			return value, fmt.Errorf("hooks: filter %q: %w", name, err)
		}

		current = next
	}

	out, err := cast[V](name, "value", current)
	if err != nil {
		return value, err
	}

	return out, nil
}

// Perform runs every action registered for name in priority order. It is
// tolerant by design: a failing action is logged against its hook name and
// the remaining actions still run. Nothing is returned — an action cannot
// corrupt the corpus, so its failure cannot fail the build. A nil registry
// performs nothing.
func Perform(r *Registry, name string, ctx any) {
	if r == nil {
		return
	}

	r.mu.RLock()
	list := r.actions[name]

	if len(list) == 0 {
		r.mu.RUnlock()

		return
	}

	chain := make([]actionEntry, len(list))
	copy(chain, list)
	r.mu.RUnlock()

	for _, a := range chain {
		if err := a.fn(ctx); err != nil {
			report := hexlog.NewErrorReport(context.Background(), err)
			report.LogMessage = "site hooks: action failed"
			report.Operation = "site.hook"
			report.Cause = err
			report.LocalAttrs = []hexlog.Attr{hexlog.String("hook", name)}
			hexlog.ReportError(context.Background(), report)
		}
	}
}
