// Package provider holds this application's service providers.
package provider

import (
	"io/fs"

	"github.com/jordanbrauer/hex/config/provider"
	dbprovider "github.com/jordanbrauer/hex/db/provider"
	logprovider "github.com/jordanbrauer/hex/log/provider"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	webprovider "github.com/jordanbrauer/hex/web/provider"

	"github.com/jordanbrauer/hex/examples/widgets/config"
)

// Config wires the app's configuration. Framework defaults layer first, then
// the app's own config directory overrides them.
func Config() *provider.Provider {
	return &provider.Provider{
		Sources: []fs.FS{
			logprovider.Configs(),
			luaprovider.Configs(),
			dbprovider.Configs(),
			webprovider.Configs(),
			config.Files,
		},
		EnvMap:     config.Files,
		EnvMapFile: config.EnvMapFile,
	}
}
