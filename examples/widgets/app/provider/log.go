package provider

import (
	"github.com/jordanbrauer/hex/log/provider"
)

// Log wires the framework log provider so configured log settings apply
// before other providers boot.
func Log() *provider.Provider {
	return &provider.Provider{}
}
