package repl

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

// Catalog is the optional metadata seam the REPL uses to derive model and
// action counts for the HUD. Implementations must return cached metadata and
// must not query a database on each call; the REPL never imports hex/model.
type Catalog interface {
	// ModelCount returns the number of registered models.
	ModelCount() int
	// ActionCount returns the total number of registered model actions.
	ActionCount() int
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
// text; an empty string omits the segment for that render.
type HUDSegment struct {
	// Name uniquely identifies the segment within a registry.
	Name string
	// Render produces the segment text for the given context.
	Render func(HUDContext) string
}

// HUDRegistry is an ordered collection of HUD segments. It is safe for
// concurrent registration and rendering by providers and UI hooks.
type HUDRegistry struct {
	mu       sync.RWMutex
	segments []HUDSegment
}

// NewHUDRegistry creates an empty HUD segment registry.
func NewHUDRegistry() *HUDRegistry {
	return &HUDRegistry{}
}

// Register appends a HUD segment. Names must be non-empty and unique and
// Render must be non-nil.
func (r *HUDRegistry) Register(seg HUDSegment) error {
	if strings.TrimSpace(seg.Name) == "" {
		return errors.New("repl: HUD segment name cannot be empty")
	}

	if seg.Render == nil {
		return fmt.Errorf("repl: HUD segment %q has nil renderer", seg.Name)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	for _, existing := range r.segments {
		if existing.Name == seg.Name {
			return fmt.Errorf("repl: duplicate HUD segment %q", seg.Name)
		}
	}

	r.segments = append(r.segments, seg)

	return nil
}

// Unregister removes the segment named name and reports whether one existed.
func (r *HUDRegistry) Unregister(name string) bool {
	if r == nil {
		return false
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	for i, seg := range r.segments {
		if seg.Name != name {
			continue
		}

		r.segments = append(r.segments[:i], r.segments[i+1:]...)

		return true
	}

	return false
}

// Segments returns a copy of the registered segments in render order.
func (r *HUDRegistry) Segments() []HUDSegment {
	if r == nil {
		return nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]HUDSegment, len(r.segments))
	copy(out, r.segments)

	return out
}

// Render evaluates every segment and joins the non-empty results in
// registration order.
func (r *HUDRegistry) Render(ctx HUDContext) string {
	if r == nil {
		return ""
	}

	segments := r.Segments()

	parts := make([]string, 0, len(segments))

	for _, seg := range segments {
		if seg.Render == nil {
			continue
		}

		text := strings.TrimSpace(seg.Render(ctx))
		if text != "" {
			parts = append(parts, text)
		}
	}

	return strings.Join(parts, " | ")
}

// has reports whether a segment with name is already registered.
func (r *HUDRegistry) has(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, seg := range r.segments {
		if seg.Name == name {
			return true
		}
	}

	return false
}

// defaultHUDSegments returns the minimal built-in HUD segments: app/env,
// language/mode, and model/action counts when a catalog is present.
func defaultHUDSegments() []HUDSegment {
	return []HUDSegment{
		{
			Name: "app",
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
			Name: "mode",
			Render: func(ctx HUDContext) string {
				mode := ctx.Mode
				if mode == "" {
					mode = "default"
				}

				return "mode: " + mode
			},
		},
		{
			Name: "catalog",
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
