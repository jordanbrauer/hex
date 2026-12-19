//go:build !unix

package file

import (
	"io/fs"
	"os"
)

// permissionsSecure is a no-op on platforms without Unix permission bits; the
// regular-file check and symlink rejection still apply.
func permissionsSecure(mode fs.FileMode) bool {
	return mode.Perm()&0o400 != 0
}

// openNoFollow falls back to os.Open on platforms without O_NOFOLLOW. The
// caller rejects symlinks with Lstat before opening, but this cannot close the
// same TOCTOU window that O_NOFOLLOW closes on Unix.
func openNoFollow(path string) (*os.File, error) {
	return os.Open(path)
}

// isSymlinkOpenError is false on platforms without O_NOFOLLOW/ELOOP; Lstat
// checks still reject symlinks before opening.
func isSymlinkOpenError(error) bool {
	return false
}
