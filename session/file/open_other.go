//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package file

import "os"

// openNoFollow falls back to os.Open on platforms without O_NOFOLLOW. The
// caller still rejects symlinks with Lstat before opening, and the opened file
// must be a regular file.
func openNoFollow(path string) (*os.File, error) {
	return os.Open(path)
}
