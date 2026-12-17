package provider

import (
	"github.com/jordanbrauer/hex/repl/provider"
)

// Repl wires the REPL surface service and hook scope that back the `hex repl`
// command.
func Repl() *provider.Provider {
	return provider.Repl()
}
