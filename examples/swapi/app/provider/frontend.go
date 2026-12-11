package provider

import (
	"os"

	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/disk"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"
)

// assetsFromDisk builds the built-frontend asset set from the "disk.web"
// disk configured in config/disk.toml. `just build-fe` writes dist/web and
// web/provider mounts the set under /assets.
func assetsFromDisk(app provider.Application) (*asset.Assets, error) {
	built, err := container.Make[disk.Disk](app, "disk.web")
	if err != nil {
		return nil, err
	}

	return asset.New(asset.Options{Source: built})
}

// publicFiles serves the hand-authored files in web/public at /. The
// frontend build never writes there: dist/web is served under /assets.
func publicFiles(srv *web.Server) error {
	return srv.Static(web.StaticOptions{FS: os.DirFS("web/public"), Prefix: "/"})
}
