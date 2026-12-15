// Package provider wires the example application providers.
package provider

import (
	"io/fs"

	configprovider "github.com/jordanbrauer/hex/config/provider"
	logprovider "github.com/jordanbrauer/hex/log/provider"
	webprovider "github.com/jordanbrauer/hex/web/provider"
)

// Config loads framework defaults for the providers this example uses.
func Config() *configprovider.Provider {
	return &configprovider.Provider{
		Sources: []fs.FS{
			logprovider.Configs(),
			webprovider.Configs(),
		},
	}
}
