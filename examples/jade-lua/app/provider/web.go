package provider

import (
	"os"

	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/provider"
	webprovider "github.com/jordanbrauer/hex/web/provider"
)

// Web wires the Echo server and serves the Vite-built frontend from dist/web
// under /assets. Build it with `pnpm --dir web run build`; view/provider
// injects asset() so Pug templates resolve those built URLs.
func Web() *webprovider.Provider {
	return &webprovider.Provider{
		Namespace: "server",
		AssetsFrom: func(provider.Application) (*asset.Assets, error) {
			return asset.New(asset.Options{
				Source: asset.FromFS(os.DirFS("dist/web")),
			})
		},
	}
}
