package repl

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

// ActionMetadata is cached, read-only metadata for one model action shown by
// the model/action browser panel. It is a plain value so hex/repl never imports
// hex/model or touches a database.
type ActionMetadata struct {
	// Name is the action's operation name (for example "index" or "publish").
	Name string
	// Description is optional human-readable documentation for the action.
	Description string
	// Kind is the action's semantic kind (for example "index" or "custom").
	Kind string
	// Transactional reports whether the action runs in the write transaction
	// pipeline by default.
	Transactional bool
}

// ModelMetadata is cached, read-only metadata for one model shown by the
// model/action browser panel. Providers and catalog adapters build it once from
// their own metadata; the browser never queries a database or imports hex/model.
type ModelMetadata struct {
	// Name is the model's Go type/display name.
	Name string
	// Table is the model's table name when known.
	Table string
	// Collection is the model's surface collection name when known.
	Collection string
	// Actions lists the model's actions in deterministic order.
	Actions []ActionMetadata
}

// ModelCatalog is an optional Catalog capability: a catalog that can list
// cached model/action metadata for the browser panel in addition to counts.
// Implementations must return cached metadata and must not query a database on
// each call.
type ModelCatalog interface {
	Catalog
	// Models returns cached model metadata in deterministic order.
	Models() []ModelMetadata
}

// BrowserRegistry is an ordered registry of provider-contributed model/action
// metadata shown by the REPL browser panel. It is safe for concurrent
// registration and rendering by providers. Entries are returned in
// registration order and override same-named catalog metadata in place.
type BrowserRegistry struct {
	mu     sync.RWMutex
	models []ModelMetadata
	byName map[string]int
}

// NewBrowserRegistry creates an empty model metadata registry.
func NewBrowserRegistry() *BrowserRegistry {
	return &BrowserRegistry{byName: map[string]int{}}
}

// Register adds or replaces one provider-contributed model metadata entry.
// Name must be non-empty, action names must be non-empty and unique within the
// model, and replacing an entry preserves its original position.
func (r *BrowserRegistry) Register(meta ModelMetadata) error {
	name := strings.TrimSpace(meta.Name)
	if name == "" {
		return errors.New("repl: model metadata name cannot be empty")
	}

	meta.Name = name
	meta.Actions = append([]ActionMetadata(nil), meta.Actions...)

	seenActions := make(map[string]bool, len(meta.Actions))

	for i := range meta.Actions {
		actionName := strings.TrimSpace(meta.Actions[i].Name)
		if actionName == "" {
			return fmt.Errorf("repl: model %q has an action with an empty name", name)
		}

		if seenActions[actionName] {
			return fmt.Errorf("repl: model %q has duplicate action %q", name, actionName)
		}

		seenActions[actionName] = true
		meta.Actions[i].Name = actionName
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.byName == nil {
		r.byName = map[string]int{}
	}

	if idx, ok := r.byName[name]; ok {
		r.models[idx] = cloneModelMetadata(meta)

		return nil
	}

	r.byName[name] = len(r.models)
	r.models = append(r.models, cloneModelMetadata(meta))

	return nil
}

// Unregister removes the model metadata named name and reports whether one
// existed.
func (r *BrowserRegistry) Unregister(name string) bool {
	if r == nil {
		return false
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	trimmed := strings.TrimSpace(name)

	idx, ok := r.byName[trimmed]
	if !ok {
		return false
	}

	r.models = append(r.models[:idx], r.models[idx+1:]...)
	delete(r.byName, trimmed)

	for i := idx; i < len(r.models); i++ {
		r.byName[r.models[i].Name] = i
	}

	return true
}

// Models returns a deep copy of the registered model metadata in registration
// order.
func (r *BrowserRegistry) Models() []ModelMetadata {
	if r == nil {
		return nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ModelMetadata, len(r.models))
	for i := range r.models {
		out[i] = cloneModelMetadata(r.models[i])
	}

	return out
}

// cloneModelMetadata copies meta and its action slice so callers cannot mutate
// registry-owned state.
func cloneModelMetadata(meta ModelMetadata) ModelMetadata {
	meta.Actions = append([]ActionMetadata(nil), meta.Actions...)

	return meta
}

// mergedBrowserModels combines optional catalog metadata with provider
// registrations deterministically: catalog models keep catalog order, custom
// entries override same-named models in place, and new custom entries append in
// registration order.
func mergedBrowserModels(catalog Catalog, custom *BrowserRegistry) []ModelMetadata {
	var out []ModelMetadata

	if lister, ok := catalog.(ModelCatalog); ok && lister != nil {
		for _, meta := range lister.Models() {
			meta = cloneModelMetadata(meta)
			if idx := modelIndex(out, meta.Name); idx >= 0 {
				out[idx] = meta
			} else {
				out = append(out, meta)
			}
		}
	}

	if custom != nil {
		for _, meta := range custom.Models() {
			if idx := modelIndex(out, meta.Name); idx >= 0 {
				out[idx] = meta

				continue
			}

			out = append(out, meta)
		}
	}

	return out
}

// modelIndex returns the index of name in models, or -1.
func modelIndex(models []ModelMetadata, name string) int {
	for i := range models {
		if models[i].Name == name {
			return i
		}
	}

	return -1
}
