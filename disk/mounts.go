package disk

import (
	"errors"
	"fmt"
	"strings"
)

// ErrUnknownMount is returned when a mount name, or a DSN's authority, does
// not match a configured mount.
var ErrUnknownMount = errors.New("disk: unknown mount")

// ErrDriverMismatch is returned when a DSN's scheme does not match the driver
// its mount is configured with.
var ErrDriverMismatch = errors.New("disk: mount driver mismatch")

// Mount pairs a configured disk with the name and driver that address it.
//
// A mount is the configuration-time identity of a disk: hex/disk/provider
// builds one per [disks.<name>] entry, using the entry's driver as the DSN
// scheme. The disk itself is the ordinary Disk interface — a mount adds no
// operations, only a name and a driver to resolve it by.
type Mount struct {
	// Name is the configured mount name, e.g. "media". It is the authority
	// of a DSN written against this mount and the name accepted by
	// Mounts.Disk.
	Name string

	// Driver is the configured driver name, e.g. "local" or "s3". It is
	// the scheme a DSN written against this mount must use, so a
	// misconfigured S3 URL cannot be silently served by a local disk.
	Driver string

	// Disk is the backend mounted under Name.
	Disk Disk
}

// Mounts resolves configured disks by mount name and by DSN. It is built once
// from configuration — hex/disk/provider binds it as "disk.mounts" — and is
// safe for concurrent use; there is no runtime remounting.
//
// A DSN is <driver>://<mount-name>/<path>, for example
// "s3://media/avatars/42.png" or "local://uploads/backup.zip". The scheme must
// match the mount's configured Driver (matched case-insensitively, like URL
// schemes) and the path is relative to the mount's root, following the same
// rules as CleanPath. A reference without "://" is a plain path on the default
// mount.
type Mounts struct {
	defaultName string
	defaultDisk Disk
	byName      map[string]Mount
}

// NewMounts returns a resolver over mounts whose default mount is defaultName.
// It returns an error when the default is not among mounts, when a mount has no
// name, driver, or disk, or when two mounts share a name. Configuration is read
// once here; Mounts itself never mutates.
func NewMounts(defaultName string, mounts ...Mount) (*Mounts, error) {
	if defaultName == "" {
		return nil, errors.New("disk: mounts: default name is required")
	}

	m := &Mounts{
		defaultName: defaultName,
		byName:      make(map[string]Mount, len(mounts)),
	}

	for i, mount := range mounts {
		switch {
		case mount.Name == "":
			return nil, fmt.Errorf("disk: mounts: entry %d has no name", i+1)
		case mount.Driver == "":
			return nil, fmt.Errorf("disk: mounts: mount %q has no driver", mount.Name)
		case mount.Disk == nil:
			return nil, fmt.Errorf("disk: mounts: mount %q has no disk", mount.Name)
		}

		if _, duplicate := m.byName[mount.Name]; duplicate {
			return nil, fmt.Errorf("disk: mounts: mount %q is configured twice", mount.Name)
		}

		m.byName[mount.Name] = mount
	}

	def, ok := m.byName[defaultName]
	if !ok {
		return nil, fmt.Errorf("disk: mounts: default %q is not a configured mount", defaultName)
	}

	m.defaultDisk = def.Disk

	return m, nil
}

// Default returns the disk mounted under the resolver's default name.
func (m *Mounts) Default() Disk {
	if m == nil {
		return nil
	}

	return m.defaultDisk
}

// Disk returns the disk configured under name. An unknown name reports
// ErrUnknownMount; it never falls back to the default disk.
func (m *Mounts) Disk(name string) (Disk, error) {
	if m == nil {
		return nil, errors.New("disk: no mounts configured")
	}

	mount, ok := m.byName[name]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownMount, name)
	}

	return mount.Disk, nil
}

// Resolve turns a reference into a disk and a cleaned, relative path.
//
// A reference containing "://" is a DSN: the scheme is the driver, the
// authority is the mount name, and the rest is the path. A reference without
// "://" is a plain path on the default disk, so a single-slash typo such as
// "s3:/media/x" is a relative path rather than a DSN. A DSN must carry a
// non-empty path; address a mount root with "<driver>://<mount>/.".
//
// Paths go through CleanPath, so an absolute path or a ".." segment reports
// ErrInvalidPath rather than escaping the mount; an unknown authority reports
// ErrUnknownMount; and a scheme that does not match the mount's driver reports
// ErrDriverMismatch. Resolution never silently falls back to another disk.
func (m *Mounts) Resolve(ref string) (Disk, string, error) {
	if m == nil {
		return nil, "", errors.New("disk: no mounts configured")
	}

	scheme, name, p, isDSN := splitDSN(ref)
	if !isDSN {
		if m.defaultDisk == nil {
			return nil, "", errors.New("disk: no default mount configured")
		}

		clean, err := cleanPath(ref)
		if err != nil {
			return nil, "", fmt.Errorf("disk: resolve %q: %w", ref, err)
		}

		return m.defaultDisk, clean, nil
	}

	mount, ok := m.byName[name]
	if !ok {
		return nil, "", fmt.Errorf("%w: %q", ErrUnknownMount, name)
	}

	if !strings.EqualFold(scheme, mount.Driver) {
		return nil, "", fmt.Errorf("%w: %q is served by driver %q, not %q", ErrDriverMismatch, name, mount.Driver, scheme)
	}

	clean, err := cleanPath(p)
	if err != nil {
		return nil, "", fmt.Errorf("disk: resolve %q: %w", ref, err)
	}

	return mount.Disk, clean, nil
}

// splitDSN splits a DSN reference into its scheme, authority, and path. It
// reports false for a reference without "://", which is a plain path. The
// separating slash after the authority is dropped, so the path goes through
// cleanPath exactly like a plain reference.
func splitDSN(ref string) (scheme, name, p string, isDSN bool) {
	const separator = "://"

	i := strings.Index(ref, separator)
	if i < 0 {
		return "", "", "", false
	}

	scheme = ref[:i]
	rest := ref[i+len(separator):]

	if j := strings.IndexByte(rest, '/'); j >= 0 {
		return scheme, rest[:j], rest[j+1:], true
	}

	return scheme, rest, "", true
}
