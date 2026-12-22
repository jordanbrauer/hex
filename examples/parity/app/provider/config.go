// Package provider holds the parity fixture's service providers.
package provider

import (
	"io/fs"
	"os"
	"path/filepath"

	authprovider "github.com/jordanbrauer/hex/auth/provider"
	cacheprovider "github.com/jordanbrauer/hex/cache/provider"
	hexconfig "github.com/jordanbrauer/hex/config"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	dbprovider "github.com/jordanbrauer/hex/db/provider"
	diskprovider "github.com/jordanbrauer/hex/disk/provider"
	logprovider "github.com/jordanbrauer/hex/log/provider"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	mcpprovider "github.com/jordanbrauer/hex/mcp/provider"
	sessionprovider "github.com/jordanbrauer/hex/session/provider"
	webprovider "github.com/jordanbrauer/hex/web/provider"

	appconfig "github.com/jordanbrauer/hex/examples/parity/config"
)

// Config wires the layered config stack: framework defaults under the "hex"
// source, app project config under "app", an on-disk user override directory,
// and env bindings from env.yaml.
func Config() *configprovider.Provider {
	userDir := os.Getenv("PARITY_USER_CONFIG_DIR")
	if userDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			base = "."
		}
		userDir = filepath.Join(base, "parity")
	}

	fw := func(fsys fs.FS) fs.FS {
		return hexconfig.Source{Name: "hex", FS: fsys}
	}

	return &configprovider.Provider{
		Sources: []fs.FS{
			fw(logprovider.Configs()),
			fw(luaprovider.Configs()),
			fw(dbprovider.Configs()),
			fw(cacheprovider.Configs()),
			fw(diskprovider.Configs()),
			fw(sessionprovider.Configs()),
			fw(authprovider.Configs()),
			fw(webprovider.Configs()),
			fw(mcpprovider.Configs()),
			hexconfig.Source{Name: "app", FS: appconfig.Files},
		},
		UserDir:    userDir,
		EnvMap:     appconfig.Files,
		EnvMapFile: appconfig.EnvMapFile,
	}
}
