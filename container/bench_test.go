package container_test

import (
	"testing"

	"github.com/jordanbrauer/hex/container"
)

// BenchmarkMake measures a three-deep nested resolution (a -> b -> c), the
// shape where cycle detection runs on every hop. It exists to keep the
// resolution path honest: cycle tracking must not require a runtime stack
// capture or a global lock.
func BenchmarkMake(b *testing.B) {
	c := container.New()

	c.Bind("c", func(*container.Container) (any, error) { return "leaf", nil })
	c.Bind("b", func(inner *container.Container) (any, error) {
		return container.Make[string](inner, "c")
	})
	c.Bind("a", func(inner *container.Container) (any, error) {
		return container.Make[string](inner, "b")
	})

	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		if _, err := c.Make("a"); err != nil {
			b.Fatal(err)
		}
	}
}
