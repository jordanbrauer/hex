package provider

import (
	logprovider "github.com/jordanbrauer/hex/log/provider"
)

// Log wires hex/log's config-driven provider.
func Log() *logprovider.Provider {
	return &logprovider.Provider{}
}
