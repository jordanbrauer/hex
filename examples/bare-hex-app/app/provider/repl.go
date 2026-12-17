package provider

import (
	"github.com/jordanbrauer/hex/repl/provider"
)

// Repl wires hex's first-class REPL surface and `repl` command service.
func Repl() *provider.Provider {
	return provider.Repl()
}
