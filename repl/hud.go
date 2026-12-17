package repl

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"

	"github.com/jordanbrauer/hex/tui/markup"
)

// Catalog is the optional metadata seam the REPL uses to derive model and
// action counts for the HUD. Implementations must return cached metadata and
// must not query a database on each call; the REPL never imports hex/model.
// Catalogs that can also list metadata for the browser panel implement
// ModelCatalog.
type Catalog interface {
	// ModelCount returns the number of registered models.
	ModelCount() int
	// ActionCount returns the total number of registered model actions.
	ActionCount() int
}

// HUDAlign selects the horizontal group a HUD segment renders in: left, center
// or right. Groups are composed against HUDContext.Width.
type HUDAlign int

const (
	// HUDAlignLeft places the segment in the left group (the default).
	HUDAlignLeft HUDAlign = iota
	// HUDAlignCenter places the segment in the centered group.
	HUDAlignCenter
	// HUDAlignRight places the segment in the right group.
	HUDAlignRight
)

// String returns the lowercase alignment name used by Lua and docs.
func (a HUDAlign) String() string {
	switch a {
	case HUDAlignCenter:
		return "center"
	case HUDAlignRight:
		return "right"
	default:
		return "left"
	}
}

// HUDUpdate selects how often a HUD segment's renderer runs. The default
// caches rendered text until the HUD context changes or the registry is
// invalidated/updated, so providers never query a database on every render
// tick.
type HUDUpdate int

const (
	// HUDUpdateOnChange renders on context changes, registry updates, or an
	// explicit Invalidate call (the default).
	HUDUpdateOnChange HUDUpdate = iota
	// HUDUpdateOnRender renders on every HUD render. Use only for cheap,
	// in-memory status values.
	HUDUpdateOnRender
)

// String returns the lowercase update name used by Lua and docs.
func (u HUDUpdate) String() string {
	if u == HUDUpdateOnRender {
		return "render"
	}

	return "change"
}

// HUDContext carries the runtime values HUD segments render from.
type HUDContext struct {
	// AppName is the application name shown in the app/environment segment.
	AppName string
	// Env is the environment label (for example "local" or "production").
	Env string
	// Mode is the active language or REPL mode name.
	Mode string
	// Catalog is the optional model catalog metadata source.
	Catalog Catalog
	// Width is the current viewport width in terminal cells.
	Width int
}

// HUDSegment is one named statusline segment. Render returns inline markup
// text; an empty string omits the segment for that render. Order sorts
// segments within their alignment group (lower first; ties keep registration
// order), Align places the segment left/center/right, and Update controls
// caching.
type HUDSegment struct {
	// Name uniquely identifies the segment within a registry.
	Name string
	// Render produces the segment text for the given context.
	Render func(HUDContext) string
	// Order sorts segments within the same alignment group; lower values
	// render first. Zero keeps registration order relative to peers.
	Order int
	// Align selects the left, center, or right HUD group.
	Align HUDAlign
	// Update controls when Render is invoked; zero caches on context changes.
	Update HUDUpdate
}

// hudEntry stores one registered segment with its registration sequence and
// per-entry render cache.
type hudEntry struct {
	segment    HUDSegment
	seq        uint64
	cacheValid bool
	cacheKey   hudContextKey
	cacheGen   uint64
	cacheText  string
}

// hudContextKey is the comparable subset of HUDContext that invalidates cached
// segment render output.
type hudContextKey struct {
	appName string
	env     string
	mode    string
	width   int
	catalog string
}

// hudKeyFor derives the cache key for ctx without invoking catalog methods.
func hudKeyFor(ctx HUDContext) hudContextKey {
	return hudContextKey{
		appName: ctx.AppName,
		env:     ctx.Env,
		mode:    ctx.Mode,
		width:   ctx.Width,
		catalog: catalogIdentity(ctx.Catalog),
	}
}

// catalogIdentity returns a stable identity for a Catalog interface value
// without calling ModelCount/ActionCount.
func catalogIdentity(c Catalog) string {
	if c == nil {
		return ""
	}

	v := reflect.ValueOf(c)
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return fmt.Sprintf("%T:%x", c, v.Pointer())
	default:
		return fmt.Sprintf("%T:%v", c, c)
	}
}

// HUDRegistry is an ordered collection of HUD segments. It is safe for
// concurrent registration and rendering by providers and UI hooks. Segments are
// ordered deterministically by alignment group, Order, then registration
// sequence, and render output is cached by default until the context changes or
// the registry is invalidated.
type HUDRegistry struct {
	mu         sync.RWMutex
	segments   []hudEntry
	nextSeq    uint64
	generation uint64
}

// NewHUDRegistry creates an empty HUD segment registry.
func NewHUDRegistry() *HUDRegistry {
	return &HUDRegistry{}
}

// Register appends a HUD segment. Names must be non-empty and unique, Render
// must be non-nil, and Align/Update must be valid enum values.
func (r *HUDRegistry) Register(seg HUDSegment) error {
	if err := validateHUDSegment(seg); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	for _, existing := range r.segments {
		if existing.segment.Name == seg.Name {
			return fmt.Errorf("repl: duplicate HUD segment %q", seg.Name)
		}
	}

	r.nextSeq++
	r.segments = append(r.segments, hudEntry{segment: seg, seq: r.nextSeq})
	r.generation++

	return nil
}

// Update replaces the segment with the same Name, preserving its registration
// sequence and clearing its cached render. It is the runtime status-update seam
// for providers.
func (r *HUDRegistry) Update(seg HUDSegment) error {
	if err := validateHUDSegment(seg); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.segments {
		if r.segments[i].segment.Name != seg.Name {
			continue
		}

		r.segments[i].segment = seg
		r.segments[i].cacheValid = false
		r.segments[i].cacheText = ""
		r.generation++

		return nil
	}

	return fmt.Errorf("repl: unknown HUD segment %q", seg.Name)
}

// Invalidate clears all cached HUD render output so the next render recomputes
// provider segments. Components call it on lifecycle events; providers may call
// it after updating cached metadata.
func (r *HUDRegistry) Invalidate() {
	if r == nil {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.generation++
}

// validateHUDSegment checks segment name, renderer, and enum values.
func validateHUDSegment(seg HUDSegment) error {
	if strings.TrimSpace(seg.Name) == "" {
		return errors.New("repl: HUD segment name cannot be empty")
	}

	if seg.Render == nil {
		return fmt.Errorf("repl: HUD segment %q has nil renderer", seg.Name)
	}

	if seg.Align < HUDAlignLeft || seg.Align > HUDAlignRight {
		return fmt.Errorf("repl: HUD segment %q has invalid alignment %d", seg.Name, seg.Align)
	}

	if seg.Update < HUDUpdateOnChange || seg.Update > HUDUpdateOnRender {
		return fmt.Errorf("repl: HUD segment %q has invalid update policy %d", seg.Name, seg.Update)
	}

	return nil
}

// Unregister removes the segment named name and reports whether one existed.
func (r *HUDRegistry) Unregister(name string) bool {
	if r == nil {
		return false
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	for i, entry := range r.segments {
		if entry.segment.Name != name {
			continue
		}

		r.segments = append(r.segments[:i], r.segments[i+1:]...)
		r.generation++

		return true
	}

	return false
}

// Segments returns a copy of the registered segments in deterministic render
// order: alignment group (left, center, right), then Order, then registration
// sequence.
func (r *HUDRegistry) Segments() []HUDSegment {
	if r == nil {
		return nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	entries := r.sortedEntriesLocked()
	out := make([]HUDSegment, len(entries))

	for i := range entries {
		out[i] = entries[i].segment
	}

	return out
}

// sortedEntriesLocked returns a sorted copy of the registry entries. Callers
// hold r.mu.
func (r *HUDRegistry) sortedEntriesLocked() []hudEntry {
	entries := append([]hudEntry(nil), r.segments...)
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.segment.Align != b.segment.Align {
			return a.segment.Align < b.segment.Align
		}

		if a.segment.Order != b.segment.Order {
			return a.segment.Order < b.segment.Order
		}

		return a.seq < b.seq
	})

	return entries
}

// Render evaluates every segment with deterministic ordering, caches on-change
// segments, and composes left/center/right groups against ctx.Width. With a
// non-positive width it joins active segments with " | " in deterministic
// order.
func (r *HUDRegistry) Render(ctx HUDContext) string {
	if r == nil {
		return ""
	}

	key := hudKeyFor(ctx)

	r.mu.RLock()
	generation := r.generation
	entries := r.sortedEntriesLocked()
	r.mu.RUnlock()

	var left, center, right []string

	for i := range entries {
		entry := entries[i]
		text := entry.cacheText

		needsRender := entry.segment.Update == HUDUpdateOnRender ||
			!entry.cacheValid ||
			entry.cacheGen != generation ||
			entry.cacheKey != key

		if needsRender {
			text = strings.TrimSpace(entry.segment.Render(ctx))
			if entry.segment.Update != HUDUpdateOnRender {
				r.storeCachedRender(generation, entry.segment.Name, key, text)
			}
		}

		if text == "" {
			continue
		}

		switch entry.segment.Align {
		case HUDAlignCenter:
			center = append(center, text)
		case HUDAlignRight:
			right = append(right, text)
		default:
			left = append(left, text)
		}
	}

	return composeHUDLine(ctx.Width, left, center, right)
}

// storeCachedRender writes the computed segment text into the entry cache when
// the registry generation is unchanged.
func (r *HUDRegistry) storeCachedRender(generation uint64, name string, key hudContextKey, text string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.generation != generation {
		return
	}

	for i := range r.segments {
		if r.segments[i].segment.Name != name {
			continue
		}

		r.segments[i].cacheValid = true
		r.segments[i].cacheKey = key
		r.segments[i].cacheGen = generation
		r.segments[i].cacheText = text

		return
	}
}

// composeHUDLine joins alignment groups into one HUD line. When width is
// unconstrained or too narrow, it degrades to a deterministic " | " join.
func composeHUDLine(width int, left, center, right []string) string {
	leftText := strings.Join(left, " | ")
	centerText := strings.Join(center, " | ")
	rightText := strings.Join(right, " | ")

	if width <= 0 {
		return joinHUDParts([]string{leftText, centerText, rightText}, " | ")
	}

	fallbackParts := make([]string, 0, len(left)+len(center)+len(right))
	fallbackParts = append(fallbackParts, left...)
	fallbackParts = append(fallbackParts, center...)
	fallbackParts = append(fallbackParts, right...)

	fallback := strings.Join(fallbackParts, " | ")

	lw := markupDisplayWidth(leftText)
	cw := markupDisplayWidth(centerText)
	rw := markupDisplayWidth(rightText)

	switch {
	case leftText != "" && centerText == "" && rightText == "":
		return leftText
	case leftText == "" && centerText != "" && rightText == "":
		start := (width - cw) / 2
		if start < 0 {
			return fallback
		}

		return strings.Repeat(" ", start) + centerText
	case leftText == "" && centerText == "" && rightText != "":
		start := width - rw
		if start < 0 {
			return fallback
		}

		return strings.Repeat(" ", start) + rightText
	case leftText != "" && centerText == "" && rightText != "":
		gap := width - lw - rw
		if gap < 1 {
			return fallback
		}

		return leftText + strings.Repeat(" ", gap) + rightText
	case leftText != "" && centerText != "" && rightText == "":
		start := max((width-cw)/2, lw+1)
		if start+cw > width {
			return fallback
		}

		return leftText + strings.Repeat(" ", start-lw) + centerText
	case leftText == "" && centerText != "" && rightText != "":
		start := (width - cw) / 2
		rightStart := width - rw
		if start < 0 || start+cw >= rightStart {
			return fallback
		}

		return strings.Repeat(" ", start) + centerText +
			strings.Repeat(" ", rightStart-start-cw) + rightText
	default:
		start := max((width-cw)/2, lw+1)
		rightStart := width - rw
		if start+cw >= rightStart {
			return fallback
		}

		return leftText + strings.Repeat(" ", start-lw) + centerText +
			strings.Repeat(" ", rightStart-start-cw) + rightText
	}
}

// joinHUDParts joins non-empty parts with sep.
func joinHUDParts(parts []string, sep string) string {
	active := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			active = append(active, part)
		}
	}

	return strings.Join(active, sep)
}

// markupDisplayWidth returns the visible terminal width of inline markup text.
func markupDisplayWidth(text string) int {
	if text == "" {
		return 0
	}

	return lipgloss.Width(markup.Parse(text))
}

// has reports whether a segment with name is already registered.
func (r *HUDRegistry) has(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, entry := range r.segments {
		if entry.segment.Name == name {
			return true
		}
	}

	return false
}

// defaultHUDSegments returns the minimal built-in HUD segments: app/env,
// language/mode, and right-aligned model/action counts when a catalog is
// present.
func defaultHUDSegments() []HUDSegment {
	return []HUDSegment{
		{
			Name:  "app",
			Order: -300,
			Align: HUDAlignLeft,
			Render: func(ctx HUDContext) string {
				parts := make([]string, 0, 2)
				if ctx.AppName != "" {
					parts = append(parts, "app: "+ctx.AppName)
				}

				if ctx.Env != "" {
					parts = append(parts, "env: "+ctx.Env)
				}

				return strings.Join(parts, "  ")
			},
		},
		{
			Name:  "mode",
			Order: -200,
			Align: HUDAlignLeft,
			Render: func(ctx HUDContext) string {
				mode := ctx.Mode
				if mode == "" {
					mode = "default"
				}

				return "mode: " + mode
			},
		},
		{
			Name:  "catalog",
			Order: -100,
			Align: HUDAlignRight,
			Render: func(ctx HUDContext) string {
				if ctx.Catalog == nil {
					return ""
				}

				return fmt.Sprintf("models: %d  actions: %d", ctx.Catalog.ModelCount(), ctx.Catalog.ActionCount())
			},
		},
	}
}

// ensureDefaultHUDSegments registers any built-in segment not already present
// so a caller-supplied registry can override a default by name.
func ensureDefaultHUDSegments(r *HUDRegistry) {
	for _, seg := range defaultHUDSegments() {
		if !r.has(seg.Name) {
			_ = r.Register(seg)
		}
	}
}
