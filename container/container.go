// Package container provides a type-safe IoC dependency injection container.
//
// A Container holds named bindings — factory functions that produce values on
// demand. Bindings are either transient (a fresh value per resolution) or
// singleton (a single value cached after the first successful resolution).
//
// Every Container derived by Make shares the state of the container it came
// from — bindings, singleton cache, and their locks — but carries the
// resolution chain that reached it. That chain is how cyclic dependencies are
// reported without inspecting goroutines: each resolution step gets its own
// copy of the path, so concurrent resolutions never share cycle-detection
// state.
//
// A factory therefore receives a container scoped to its own resolution. Use
// it to resolve that value's dependencies; do not retain it. A retained
// container keeps a stale chain, so resolving from it later can report a
// cycle that does not exist in the current call stack. For the same reason, a
// factory must resolve through the container it was handed: resolving through
// a different container — the root, an App — starts a fresh chain, so a cycle
// escaped that way recurses until the stack overflows instead of returning
// ErrCycle.
//
// The zero value of Container is not usable; call New.
package container

import (
	"errors"
	"fmt"
	"slices"
	"sync"
)

// Factory produces a value from a Container. It runs at resolution time and
// may fetch or construct dependencies from the container it receives — not
// from a different one — because that container carries the resolution chain
// used to detect cycles. The container it receives is scoped to the current
// resolution; see the package documentation before retaining it.
type Factory func(*Container) (any, error)

// resolver is the subset of Container behavior needed by the generic helpers
// Make and Must. It exists so tests and consumers can substitute a fake
// container without depending on the concrete type.
type resolver interface {
	Make(string) (any, error)
}

// ErrCycle is the sentinel wrapped by every *CycleError. Test for it with
// errors.Is.
var ErrCycle = errors.New("container: cyclic dependency detected")

// CycleError reports a cyclic resolution. Path lists the bindings in the order
// they were resolved, ending with the binding that was reached twice.
type CycleError struct {
	Path []string
}

// Error implements the error interface, rendering the resolution path the same
// way the container always has: "container: cyclic dependency detected: a ->
// b -> a".
func (e *CycleError) Error() string {
	return fmt.Sprintf("%s: %s", ErrCycle, formatCycle(e.Path))
}

// Unwrap exposes ErrCycle so errors.Is works against a cycle error returned by
// Make.
func (e *CycleError) Unwrap() error { return ErrCycle }

// state is the data every container derived from one New shares: the bindings,
// the singleton wrappers, and the mutexes guarding them. It is the only part
// of the container that is mutable or shared across goroutines.
type state struct {
	mu       sync.RWMutex
	bindings map[string]Factory
	onces    map[string]*singleton
}

// Container is an IoC dependency injection container. It is safe for
// concurrent use.
type Container struct {
	state *state

	// chain is the immutable resolution path that produced this container:
	// the names resolved, in order, to get here. Make never mutates it, so a
	// container can be shared with a factory without cross-talk between
	// sibling resolutions.
	chain []string
}

// singleton wraps a factory with sync.Once so a singleton binding runs at most
// one time regardless of concurrent resolvers.
type singleton struct {
	once     sync.Once
	factory  Factory
	instance any
	err      error
}

// New returns an empty Container ready to accept bindings.
func New() *Container {
	return &Container{state: &state{
		bindings: make(map[string]Factory),
		onces:    make(map[string]*singleton),
	}}
}

// Bind registers a transient factory under name. Each call to Make invokes the
// factory again. If name is already bound, the previous binding is replaced.
func (c *Container) Bind(name string, fn Factory) {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()

	c.state.bindings[name] = fn
	delete(c.state.onces, name)
}

// Singleton registers a factory under name that runs at most once. The
// returned value (or error) is cached and reused on every subsequent Make.
// Re-registering with Singleton or Bind clears the cached instance.
func (c *Container) Singleton(name string, fn Factory) {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()

	entry := &singleton{factory: fn}
	c.state.onces[name] = entry
	c.state.bindings[name] = func(inner *Container) (any, error) {
		entry.once.Do(func() {
			entry.instance, entry.err = entry.factory(inner)
		})

		return entry.instance, entry.err
	}
}

// Make resolves the binding named name and returns the produced value. Returns
// an error if the binding is not registered, the factory fails, or a cyclic
// resolution is detected.
func (c *Container) Make(name string) (any, error) {
	fn, ok := c.state.lookup(name)
	if !ok {
		return nil, fmt.Errorf("container: binding %q not found", name)
	}

	if slices.Contains(c.chain, name) {
		return nil, &CycleError{Path: append(slices.Clone(c.chain), name)}
	}

	// The factory gets a container of its own: same state, plus this step's
	// name on a freshly allocated chain. Nothing here is visible to sibling
	// resolutions.
	return fn(&Container{state: c.state, chain: extend(c.chain, name)})
}

// Has reports whether a binding with the given name is registered.
func (c *Container) Has(name string) bool {
	c.state.mu.RLock()
	defer c.state.mu.RUnlock()

	_, ok := c.state.bindings[name]

	return ok
}

// Count returns the number of registered bindings.
func (c *Container) Count() int {
	c.state.mu.RLock()
	defer c.state.mu.RUnlock()

	return len(c.state.bindings)
}

// List returns the names of all registered bindings in alphabetical order.
func (c *Container) List() []string {
	c.state.mu.RLock()
	defer c.state.mu.RUnlock()

	keys := make([]string, 0, len(c.state.bindings))
	for k := range c.state.bindings {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}

// Make resolves a binding by name and type-asserts the result to T. Returns an
// error if the binding is missing, the factory fails, or the produced value is
// not assignable to T.
func Make[T any](c resolver, name string) (T, error) {
	var zero T

	val, err := c.Make(name)
	if err != nil {
		return zero, err
	}

	resolved, ok := val.(T)
	if !ok {
		return zero, fmt.Errorf("container: binding %q is %T, not %T", name, val, zero)
	}

	return resolved, nil
}

// Must resolves a binding by name and type-asserts the result to T. It panics
// if the binding is missing, the factory fails, or the type does not match.
// Prefer Make in code that needs to handle errors gracefully; Must is intended
// for startup paths where a missing dependency is fatal by definition.
func Must[T any](c resolver, name string) T {
	resolved, err := Make[T](c, name)
	if err != nil {
		panic(err)
	}

	return resolved
}

// lookup returns the factory bound to name, if any.
func (s *state) lookup(name string) (Factory, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	fn, ok := s.bindings[name]

	return fn, ok
}

// extend returns chain plus name in a slice with its own backing array,
// allocated with exactly len(chain)+1 elements. Copying instead of appending to
// the parent slice is what keeps sibling resolutions from sharing storage: two
// siblings derived from the same chain must not be able to overwrite each
// other's path.
func extend(chain []string, name string) []string {
	next := make([]string, len(chain)+1)
	copy(next, chain)
	next[len(chain)] = name

	return next
}

func formatCycle(chain []string) string {
	out := ""
	for i, name := range chain {
		if i > 0 {
			out += " -> "
		}

		out += name
	}

	return out
}
