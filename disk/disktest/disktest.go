// Package disktest is the shared contract suite for hex/disk drivers.
//
// External disk drivers validate themselves by calling Run from a test in
// their own package:
//
//	package s3_test
//
//	import (
//		"testing"
//
//		"github.com/jordanbrauer/hex/disk"
//		"github.com/jordanbrauer/hex/disk/disktest"
//		"github.com/jordanbrauer/hex/disk/s3"
//	)
//
//	func TestContract(t *testing.T) {
//		disktest.Run(t, func(t *testing.T) disk.Disk {
//			return s3.New(...)
//		})
//	}
//
// The factory must return a fresh, empty disk per call and register any
// cleanup on the provided t. The suite exercises only the exported disk.Disk
// interface and the optional disk.Visibilizer interface when implemented.
package disktest

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/disk"
)

// Factory returns a fresh, empty disk driver for one subtest. It may register
// cleanup with t.
type Factory func(t *testing.T) disk.Disk

// Run executes the disk driver contract against disks created by newDisk.
func Run(t *testing.T, newDisk Factory) {
	t.Helper()

	t.Run("put get and overwrite", func(t *testing.T) {
		testPutGet(t, newDisk(t))
	})
	t.Run("reader and writer streaming", func(t *testing.T) {
		testStreaming(t, newDisk(t))
	})
	t.Run("metadata and existence", func(t *testing.T) {
		testMetadata(t, newDisk(t))
	})
	t.Run("not found semantics", func(t *testing.T) {
		testNotFound(t, newDisk(t))
	})
	t.Run("delete copy and move", func(t *testing.T) {
		testFileOps(t, newDisk(t))
	})
	t.Run("directories and listing", func(t *testing.T) {
		testDirectories(t, newDisk(t))
	})
	t.Run("invalid paths are rejected", func(t *testing.T) {
		testInvalidPaths(t, newDisk(t))
	})
	t.Run("optional url and visibility", func(t *testing.T) {
		testOptionalInterfaces(t, newDisk(t))
	})
}

func testPutGet(t *testing.T, d disk.Disk) {
	t.Helper()
	ctx := context.Background()

	if err := d.Put(ctx, "nested/dir/hello.txt", []byte("hello")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	got, err := d.Get(ctx, "nested/dir/hello.txt")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	if string(got) != "hello" {
		t.Errorf("Get = %q, want hello", got)
	}

	if err := d.Put(ctx, "nested/dir/hello.txt", []byte("replaced")); err != nil {
		t.Fatalf("Put overwrite: %v", err)
	}

	got, err = d.Get(ctx, "nested/dir/hello.txt")
	if err != nil {
		t.Fatalf("Get after overwrite: %v", err)
	}

	if string(got) != "replaced" {
		t.Errorf("Get after overwrite = %q, want replaced", got)
	}
}

func testStreaming(t *testing.T, d disk.Disk) {
	t.Helper()
	ctx := context.Background()

	if err := d.Put(ctx, "stream.txt", []byte("old content")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	w, err := d.Writer(ctx, "stream.txt")
	if err != nil {
		t.Fatalf("Writer: %v", err)
	}

	if _, err := io.WriteString(w, "new"); err != nil {
		t.Fatalf("WriteString: %v", err)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Writer.Close: %v", err)
	}

	r, err := d.Reader(ctx, "stream.txt")
	if err != nil {
		t.Fatalf("Reader: %v", err)
	}

	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}

	if err := r.Close(); err != nil {
		t.Fatalf("Reader.Close: %v", err)
	}

	if string(data) != "new" {
		t.Errorf("streamed content = %q, want new (writer must truncate)", data)
	}
}

func testMetadata(t *testing.T, d disk.Disk) {
	t.Helper()
	ctx := context.Background()

	if ok, err := d.Exists(ctx, "meta.txt"); err != nil || ok {
		t.Fatalf("Exists before Put = (%v, %v), want (false, nil)", ok, err)
	}

	before := time.Now().Add(-time.Second)

	if err := d.Put(ctx, "meta.txt", []byte("12345")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	if ok, err := d.Exists(ctx, "meta.txt"); err != nil || !ok {
		t.Errorf("Exists after Put = (%v, %v), want (true, nil)", ok, err)
	}

	size, err := d.Size(ctx, "meta.txt")
	if err != nil {
		t.Fatalf("Size: %v", err)
	}

	if size != 5 {
		t.Errorf("Size = %d, want 5", size)
	}

	mod, err := d.LastModified(ctx, "meta.txt")
	if err != nil {
		t.Fatalf("LastModified: %v", err)
	}

	if mod.Before(before) {
		t.Errorf("LastModified = %v, want >= %v", mod, before)
	}
}

func testNotFound(t *testing.T, d disk.Disk) {
	t.Helper()
	ctx := context.Background()

	if _, err := d.Get(ctx, "missing.txt"); !errors.Is(err, disk.ErrNotFound) {
		t.Errorf("Get missing error = %v, want disk.ErrNotFound", err)
	}

	if _, err := d.Reader(ctx, "missing.txt"); !errors.Is(err, disk.ErrNotFound) {
		t.Errorf("Reader missing error = %v, want disk.ErrNotFound", err)
	}

	if _, err := d.Size(ctx, "missing.txt"); !errors.Is(err, disk.ErrNotFound) {
		t.Errorf("Size missing error = %v, want disk.ErrNotFound", err)
	}

	if _, err := d.LastModified(ctx, "missing.txt"); !errors.Is(err, disk.ErrNotFound) {
		t.Errorf("LastModified missing error = %v, want disk.ErrNotFound", err)
	}
}

func testFileOps(t *testing.T, d disk.Disk) {
	t.Helper()
	ctx := context.Background()

	if err := d.Delete(ctx, "missing.txt"); err != nil {
		t.Fatalf("Delete missing: %v", err)
	}

	if err := d.Put(ctx, "src.txt", []byte("payload")); err != nil {
		t.Fatalf("Put src: %v", err)
	}

	if err := d.Copy(ctx, "src.txt", "copies/dst.txt"); err != nil {
		t.Fatalf("Copy: %v", err)
	}

	if got, err := d.Get(ctx, "src.txt"); err != nil || string(got) != "payload" {
		t.Errorf("Get src after Copy = (%q, %v), want payload", got, err)
	}

	if got, err := d.Get(ctx, "copies/dst.txt"); err != nil || string(got) != "payload" {
		t.Errorf("Get dst after Copy = (%q, %v), want payload", got, err)
	}

	if err := d.Move(ctx, "copies/dst.txt", "moved/renamed.txt"); err != nil {
		t.Fatalf("Move: %v", err)
	}

	if ok, err := d.Exists(ctx, "copies/dst.txt"); err != nil || ok {
		t.Errorf("Exists old path after Move = (%v, %v), want (false, nil)", ok, err)
	}

	if got, err := d.Get(ctx, "moved/renamed.txt"); err != nil || string(got) != "payload" {
		t.Errorf("Get moved = (%q, %v), want payload", got, err)
	}

	if err := d.Delete(ctx, "moved/renamed.txt"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if ok, err := d.Exists(ctx, "moved/renamed.txt"); err != nil || ok {
		t.Errorf("Exists after Delete = (%v, %v), want (false, nil)", ok, err)
	}
}

func testDirectories(t *testing.T, d disk.Disk) {
	t.Helper()
	ctx := context.Background()

	if err := d.MakeDirectory(ctx, "folder"); err != nil {
		t.Fatalf("MakeDirectory: %v", err)
	}

	if err := d.MakeDirectory(ctx, "folder"); err != nil {
		t.Fatalf("MakeDirectory existing: %v", err)
	}

	if err := d.Put(ctx, "folder/a.txt", []byte("a")); err != nil {
		t.Fatalf("Put a: %v", err)
	}

	if err := d.Put(ctx, "folder/sub/b.txt", []byte("b")); err != nil {
		t.Fatalf("Put b: %v", err)
	}

	entries, err := d.List(ctx, "folder")
	if err != nil {
		t.Fatalf("List folder: %v", err)
	}

	joined := strings.Join(entries, "\n")
	for _, want := range []string{"folder/a.txt", "folder/sub"} {
		if !strings.Contains(joined, want) {
			t.Errorf("List folder = %v, want entry %q", entries, want)
		}
	}

	if strings.Contains(joined, "folder/sub/b.txt") {
		t.Errorf("List folder = %v, must not be recursive", entries)
	}

	root, err := d.List(ctx, "")
	if err != nil {
		t.Fatalf("List root: %v", err)
	}

	if !strings.Contains(strings.Join(root, "\n"), "folder") {
		t.Errorf("List root = %v, want folder", root)
	}

	if err := d.DeleteDirectory(ctx, "folder"); err != nil {
		t.Fatalf("DeleteDirectory: %v", err)
	}

	if ok, err := d.Exists(ctx, "folder/a.txt"); err != nil || ok {
		t.Errorf("Exists nested file after DeleteDirectory = (%v, %v), want (false, nil)", ok, err)
	}

	if ok, err := d.Exists(ctx, "folder/sub"); err != nil || ok {
		t.Errorf("Exists subdir after DeleteDirectory = (%v, %v), want (false, nil)", ok, err)
	}
}

func testInvalidPaths(t *testing.T, d disk.Disk) {
	t.Helper()
	ctx := context.Background()

	for _, path := range []string{"", "/absolute.txt", "../escape.txt", "a/../../escape.txt"} {
		if err := d.Put(ctx, path, []byte("x")); !errors.Is(err, disk.ErrInvalidPath) {
			t.Errorf("Put(%q) error = %v, want disk.ErrInvalidPath", path, err)
		}

		if _, err := d.Get(ctx, path); !errors.Is(err, disk.ErrInvalidPath) {
			t.Errorf("Get(%q) error = %v, want disk.ErrInvalidPath", path, err)
		}
	}
}

func testOptionalInterfaces(t *testing.T, d disk.Disk) {
	t.Helper()
	ctx := context.Background()

	if err := d.Put(ctx, "optional.txt", []byte("x")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	url, err := d.URL(ctx, "optional.txt")
	if err != nil && !errors.Is(err, disk.ErrNotSupported) {
		t.Errorf("URL error = %v, want nil or disk.ErrNotSupported", err)
	}

	if err == nil && url == "" {
		t.Error("URL returned empty string, want a URL or disk.ErrNotSupported")
	}

	v, ok := d.(disk.Visibilizer)
	if !ok {
		return
	}

	if err := v.SetVisibility(ctx, "optional.txt", disk.VisibilityPublic); err != nil {
		t.Fatalf("SetVisibility public: %v", err)
	}

	got, err := v.Visibility(ctx, "optional.txt")
	if err != nil {
		t.Fatalf("Visibility: %v", err)
	}

	if got != disk.VisibilityPublic {
		t.Errorf("Visibility = %q, want public", got)
	}

	if err := v.SetVisibility(ctx, "optional.txt", disk.VisibilityPrivate); err != nil {
		t.Fatalf("SetVisibility private: %v", err)
	}

	got, err = v.Visibility(ctx, "optional.txt")
	if err != nil {
		t.Fatalf("Visibility private: %v", err)
	}

	if got != disk.VisibilityPrivate {
		t.Errorf("Visibility = %q, want private", got)
	}
}
