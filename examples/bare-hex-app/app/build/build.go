// Package build re-exports hex/build metadata under this app's namespace.
// Consumers of this codebase read build info from here so they do not
// need to import hex/build directly.
//
// Build metadata is set at compile time via ldflags on the hex/build
// package path; this package only re-exports the accessors:
//
//	go build -ldflags "-X github.com/jordanbrauer/hex/build.version=v1.0.0 \
//	                   -X github.com/jordanbrauer/hex/build.commit=$(git rev-parse HEAD) \
//	                   -X github.com/jordanbrauer/hex/build.branch=$(git rev-parse --abbrev-ref HEAD) \
//	                   -X github.com/jordanbrauer/hex/build.date=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
package build

import "github.com/jordanbrauer/hex/build"

// AppInfo carries the human-readable app identity.
type AppInfo struct {
	Name    string
	Version string
	Commit  string
	Branch  string
}

// Info returns the current build metadata.
func Info() AppInfo {
	return AppInfo{
		Name:    "bare-hex-app",
		Version: build.Version(),
		Commit:  build.Commit(),
		Branch:  build.Branch(),
	}
}
