//go:build unix

package file

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// permissionsSecure reports whether an htpasswd file grants no group or world
// access and at least permits the owner to read it.
func permissionsSecure(mode fs.FileMode) bool {
	perm := mode.Perm()

	return perm&0o077 == 0 && perm&0o400 != 0
}

// openNoFollow opens path read-only without following a final-component
// symlink, preventing a symlink swap between checks and the read.
func openNoFollow(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}

	return os.NewFile(uintptr(fd), path), nil
}

// isSymlinkOpenError reports whether opening failed because the final path
// component is a symlink rejected by O_NOFOLLOW.
func isSymlinkOpenError(err error) bool {
	return errors.Is(err, syscall.ELOOP)
}
