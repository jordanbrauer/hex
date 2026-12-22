package hextest

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jordanbrauer/hex/disk"
	"github.com/jordanbrauer/hex/disk/local"
)

// TempDisk is a hex/disk/local Disk rooted in a per-test temporary directory,
// with assertion helpers for common filesystem effects. It embeds
// *local.Local, so Put, Get, List, and every other Disk method are available
// directly.
//
// NewDisk creates the root through t.TempDir, so removal is scheduled in
// t.Cleanup and each TempDisk is isolated and safe to use from parallel tests.
type TempDisk struct {
	*local.Local

	t testing.TB
}

// NewDisk returns a TempDisk anchored at a fresh t.TempDir root. The directory
// is removed by t.Cleanup.
func NewDisk(t testing.TB) *TempDisk {
	if t == nil {
		return &TempDisk{}
	}

	t.Helper()

	diskRoot := t.TempDir()

	localDisk, err := local.New(local.Options{Root: diskRoot})
	if err != nil {
		t.Fatalf("hextest: disk: create temp disk: %v", err)

		return &TempDisk{t: t}
	}

	return &TempDisk{Local: localDisk, t: t}
}

// AssertExists fails the test unless path exists as a file or directory.
func (d *TempDisk) AssertExists(path string) {
	if d != nil && d.t != nil {
		d.t.Helper()
	}

	if d == nil || d.Local == nil {
		d.failf("AssertExists(%q): TempDisk is nil", path)

		return
	}

	exists, err := d.Exists(context.Background(), path)
	if err != nil {
		d.failf("AssertExists(%q): %v", path, err)

		return
	}

	if !exists {
		d.failf("path %q does not exist, want exists", path)
	}
}

// AssertMissing fails the test when path exists as a file or directory.
func (d *TempDisk) AssertMissing(path string) {
	if d != nil && d.t != nil {
		d.t.Helper()
	}

	if d == nil || d.Local == nil {
		d.failf("AssertMissing(%q): TempDisk is nil", path)

		return
	}

	exists, err := d.Exists(context.Background(), path)
	if err != nil {
		d.failf("AssertMissing(%q): %v", path, err)

		return
	}

	if exists {
		d.failf("path %q exists, want missing", path)
	}
}

// AssertContents fails the test unless path is a file whose bytes equal want.
func (d *TempDisk) AssertContents(path string, want []byte) {
	if d != nil && d.t != nil {
		d.t.Helper()
	}

	if d == nil || d.Local == nil {
		d.failf("AssertContents(%q): TempDisk is nil", path)

		return
	}

	got, err := d.Get(context.Background(), path)
	if err != nil {
		d.failf("AssertContents(%q): read: %v", path, err)

		return
	}

	if !bytes.Equal(got, want) {
		d.failf("contents of %q = %q, want %q", path, got, want)
	}
}

// AssertDirectory fails the test unless path exists and is a directory.
func (d *TempDisk) AssertDirectory(path string) {
	if d != nil && d.t != nil {
		d.t.Helper()
	}

	if d == nil || d.Local == nil {
		d.failf("AssertDirectory(%q): TempDisk is nil", path)

		return
	}

	clean, err := disk.CleanPath(path)
	if err != nil {
		d.failf("AssertDirectory(%q): %v", path, err)

		return
	}

	info, err := os.Stat(filepath.Join(d.Root(), filepath.FromSlash(clean)))
	if err != nil {
		d.failf("directory %q: %v", path, err)

		return
	}

	if !info.IsDir() {
		d.failf("path %q is not a directory", path)
	}
}

func (d *TempDisk) failf(format string, args ...any) {
	if d == nil || d.t == nil {
		return
	}

	d.t.Helper()
	d.t.Errorf("hextest: disk: "+format, args...)
}

// Compile-time proof of interface conformance.
var _ disk.Disk = (*TempDisk)(nil)
