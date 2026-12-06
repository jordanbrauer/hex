package container_test

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/jordanbrauer/hex/container"
)

func TestMake_indirectCycleReportsPathAndIsTyped(t *testing.T) {
	c := container.New()

	c.Bind("a", func(inner *container.Container) (any, error) { return inner.Make("b") })
	c.Bind("b", func(inner *container.Container) (any, error) { return inner.Make("c") })
	c.Bind("c", func(inner *container.Container) (any, error) { return inner.Make("a") })

	_, err := c.Make("a")
	if err == nil {
		t.Fatal("Make() returned no error for cycle a -> b -> c -> a")
	}

	const want = "container: cyclic dependency detected: a -> b -> c -> a"
	if got := err.Error(); got != want {
		t.Errorf("error = %q, want %q", got, want)
	}

	if !errors.Is(err, container.ErrCycle) {
		t.Errorf("errors.Is(err, ErrCycle) = false, want true")
	}

	var cycle *container.CycleError
	if !errors.As(err, &cycle) {
		t.Fatalf("errors.As(err, *CycleError) = false, want true (err = %v)", err)
	}

	wantPath := []string{"a", "b", "c", "a"}
	if !slices.Equal(cycle.Path, wantPath) {
		t.Errorf("CycleError.Path = %v, want %v", cycle.Path, wantPath)
	}
}

func TestMake_directCycleReportsPath(t *testing.T) {
	c := container.New()
	c.Bind("self", func(inner *container.Container) (any, error) { return inner.Make("self") })

	_, err := c.Make("self")
	if err == nil {
		t.Fatal("Make() returned no error for cycle self -> self")
	}

	const want = "container: cyclic dependency detected: self -> self"
	if got := err.Error(); got != want {
		t.Errorf("error = %q, want %q", got, want)
	}

	var cycle *container.CycleError
	if !errors.As(err, &cycle) {
		t.Fatalf("errors.As(err, *CycleError) = false, want true (err = %v)", err)
	}
}

// TestMake_diamondConcurrentResolutionSeesNoFalseCycles pins that sibling
// resolutions of the same nested dependency stay independent: left and right
// are derived from the same parent chain, both descend through shared, and no
// resolver may observe a cycle. Run with -race.
func TestMake_diamondConcurrentResolutionSeesNoFalseCycles(t *testing.T) {
	c := container.New()

	// The nested levels are deliberate: siblings branch off a chain that is
	// already several names long, the depth at which a naive append onto the
	// parent slice would start reusing its backing array. This test pins the
	// absence of false cycles under concurrency; the aliasing itself is pinned
	// by TestMake_siblingChainsStayIndependent.
	c.Bind("leaf", func(*container.Container) (any, error) { return "leaf", nil })
	c.Bind("shared", func(inner *container.Container) (any, error) {
		return container.Make[string](inner, "leaf")
	})
	c.Bind("left", func(inner *container.Container) (any, error) {
		return container.Make[string](inner, "shared")
	})
	c.Bind("right", func(inner *container.Container) (any, error) {
		return container.Make[string](inner, "shared")
	})
	c.Bind("diamond", func(inner *container.Container) (any, error) {
		left, err := container.Make[string](inner, "left")
		if err != nil {
			return nil, err
		}

		right, err := container.Make[string](inner, "right")
		if err != nil {
			return nil, err
		}

		return left + "+" + right, nil
	})
	c.Bind("inner", func(inner *container.Container) (any, error) {
		return container.Make[string](inner, "diamond")
	})
	c.Bind("top", func(inner *container.Container) (any, error) {
		return container.Make[string](inner, "inner")
	})

	const want = "leaf+leaf"

	var wg sync.WaitGroup

	for i := 0; i < 64; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < 50; j++ {
				got, err := container.Make[string](c, "top")
				if err != nil {
					t.Errorf("Make(top) error = %v, want nil (false cycle?)", err)

					return
				}

				if got != want {
					t.Errorf("Make(top) = %q, want %q", got, want)

					return
				}
			}
		}()
	}

	wg.Wait()
}

// branch is the value a sibling binding resolves to: its own resolution
// container, so the test can inspect that container's chain after the sibling
// has finished resolving.
type branch struct {
	name string
	c    *container.Container
}

// TestMake_siblingChainsStayIndependent proves the chain is copied per
// resolution: in a diamond graph (top -> inner -> diamond -> {left, right},
// both siblings descending through the same parent chain) each concurrent
// resolution keeps its own path, even when inspected after both siblings have
// resolved. A chain shared by reference (the append-onto-the-parent trap) loses
// its own name here and the sibling reports no cycle at all. Run with -race.
func TestMake_siblingChainsStayIndependent(t *testing.T) {
	c := container.New()

	c.Bind("left", func(inner *container.Container) (any, error) {
		return &branch{name: "left", c: inner}, nil
	})
	c.Bind("right", func(inner *container.Container) (any, error) {
		return &branch{name: "right", c: inner}, nil
	})
	c.Bind("diamond", func(inner *container.Container) (any, error) {
		left, err := container.Make[*branch](inner, "left")
		if err != nil {
			return nil, err
		}

		right, err := container.Make[*branch](inner, "right")
		if err != nil {
			return nil, err
		}

		return []*branch{left, right}, nil
	})
	c.Bind("inner", func(inner *container.Container) (any, error) {
		return container.Make[[]*branch](inner, "diamond")
	})
	c.Bind("top", func(inner *container.Container) (any, error) {
		return container.Make[[]*branch](inner, "inner")
	})

	var wg sync.WaitGroup

	for i := 0; i < 32; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			branches, err := container.Make[[]*branch](c, "top")
			if err != nil {
				t.Errorf("Make(top) error = %v", err)

				return
			}

			for _, b := range branches {
				// Re-entering the sibling's own name must report a cycle
				// whose path ends with that name twice — never the other
				// sibling's.
				_, err := b.c.Make(b.name)

				var cycle *container.CycleError
				if !errors.As(err, &cycle) {
					t.Errorf("branch %q: Make(%q) error = %v, want *CycleError", b.name, b.name, err)

					continue
				}

				want := []string{"top", "inner", "diamond", b.name, b.name}
				if !slices.Equal(cycle.Path, want) {
					t.Errorf("branch %q path = %v, want %v", b.name, cycle.Path, want)
				}
			}
		}()
	}

	wg.Wait()
}

// TestMake_retainedContainerReportsStaleCycle pins the documented scoping rule:
// the container handed to a factory belongs to that resolution, so retaining it
// and resolving from it later reports a cycle that the current call stack does
// not have.
func TestMake_retainedContainerReportsStaleCycle(t *testing.T) {
	c := container.New()

	var retained *container.Container

	c.Bind("a", func(inner *container.Container) (any, error) {
		retained = inner

		return "a", nil
	})

	if _, err := c.Make("a"); err != nil {
		t.Fatalf("Make(a) error = %v", err)
	}

	if retained == nil {
		t.Fatal("factory did not receive a container")
	}

	_, err := retained.Make("a")

	var cycle *container.CycleError
	if !errors.As(err, &cycle) {
		t.Fatalf("retained.Make(a) error = %v, want *CycleError", err)
	}

	wantPath := []string{"a", "a"}
	if !slices.Equal(cycle.Path, wantPath) {
		t.Errorf("CycleError.Path = %v, want %v (stale chain)", cycle.Path, wantPath)
	}

	// The root container is unaffected: its chain is still empty.
	if _, err := c.Make("a"); err != nil {
		t.Errorf("root Make(a) after stale resolution error = %v, want nil", err)
	}
}
