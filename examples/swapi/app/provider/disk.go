package provider

import (
	"github.com/jordanbrauer/hex/disk/provider"
)

// Disk binds swapi's configured disks (config/disk.toml) into the container.
// The web provider resolves the "disk.web" disk to mount the built frontend,
// so Disk registers before Web in app/boot.go.
func Disk() *provider.Provider {
	return &provider.Provider{
		Namespace: "disk",
	}
}
