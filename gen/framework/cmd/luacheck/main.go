// Command luacheck fails when a tracked framework binding stub has no Target
// in gen/framework.Catalog, catching an orphan *.d.tl left behind after a
// module leaves the catalogue or its target changes.
package main

import (
	"fmt"
	"os"

	"github.com/jordanbrauer/hex/gen/framework"
)

func main() {
	orphans, err := framework.OrphanStubs(os.DirFS("."), framework.Catalog())
	if err != nil {
		fmt.Fprintln(os.Stderr, "luacheck:", err)
		os.Exit(1)
	}

	if len(orphans) == 0 {
		return
	}

	for _, orphan := range orphans {
		fmt.Fprintf(os.Stderr, "orphan Teal type stub with no catalogue Target: %s\n", orphan)
	}

	fmt.Fprintln(os.Stderr, "Remove the stub, or restore its gen.Entry in gen/framework/catalog.go and run 'just lua'.")
	os.Exit(1)
}
