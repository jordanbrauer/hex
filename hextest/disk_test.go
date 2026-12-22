package hextest_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/hextest"
)

func TestNewDisk_supportsDiskOperationsAndAssertions(t *testing.T) {
	d := hextest.NewDisk(t)
	ctx := t.Context()

	if d.Root() == "" {
		t.Fatal("TempDisk root is empty")
	}

	if err := d.Put(ctx, "notes/today.txt", []byte("hello")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	if err := d.MakeDirectory(ctx, "uploads"); err != nil {
		t.Fatalf("MakeDirectory: %v", err)
	}

	d.AssertExists("notes/today.txt")
	d.AssertExists("uploads")
	d.AssertDirectory("uploads")
	d.AssertDirectory(".")
	d.AssertContents("notes/today.txt", []byte("hello"))
	d.AssertMissing("notes/missing.txt")
	d.AssertMissing("uploads/missing")

	if err := d.Delete(ctx, "notes/today.txt"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	d.AssertMissing("notes/today.txt")
}

func TestNewDisk_cleansUpRootOnTestEnd(t *testing.T) {
	var root string

	t.Run("inner", func(t *testing.T) {
		d := hextest.NewDisk(t)
		root = d.Root()

		if err := d.Put(t.Context(), "file.txt", []byte("x")); err != nil {
			t.Fatalf("Put: %v", err)
		}

		if _, err := os.Stat(root); err != nil {
			t.Fatalf("root missing while test runs: %v", err)
		}
	})

	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Errorf("temp disk root %q still exists after cleanup (stat err = %v)", root, err)
	}
}

func TestNewDisk_assertionsReportFailures(t *testing.T) {
	c := &captureTB{TB: t}
	d := hextest.NewDisk(c)
	ctx := t.Context()

	if err := d.Put(ctx, "file.txt", []byte("value")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	if err := d.MakeDirectory(ctx, "dir"); err != nil {
		t.Fatalf("MakeDirectory: %v", err)
	}

	d.AssertExists("file.txt")
	d.AssertMissing("missing.txt")
	d.AssertContents("file.txt", []byte("value"))
	d.AssertDirectory("dir")

	if got := c.errorText(); got != "" {
		t.Fatalf("successful assertions reported errors: %s", got)
	}

	d.AssertExists("missing.txt")
	d.AssertMissing("file.txt")
	d.AssertContents("file.txt", []byte("other"))
	d.AssertContents("missing.txt", []byte("value"))
	d.AssertDirectory("file.txt")
	d.AssertDirectory("missing-dir")
	d.AssertExists("../escape")

	got := c.errorText()
	for _, want := range []string{
		`path "missing.txt" does not exist, want exists`,
		`path "file.txt" exists, want missing`,
		`contents of "file.txt" = "value", want "other"`,
		`AssertContents("missing.txt"): read:`,
		`path "file.txt" is not a directory`,
		`directory "missing-dir":`,
		`AssertExists("../escape"):`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("errors missing %q:\n%s", want, got)
		}
	}
}

func TestNewDisk_isolatesParallelRoots(t *testing.T) {
	for i := range 4 {
		t.Run("disk", func(t *testing.T) {
			t.Parallel()

			d := hextest.NewDisk(t)
			name := fmt.Sprintf("file-%d.txt", i)

			if err := d.Put(t.Context(), name, []byte(name)); err != nil {
				t.Fatalf("Put: %v", err)
			}

			d.AssertContents(name, []byte(name))
			d.AssertMissing("other.txt")
		})
	}
}

func TestTempDisk_nilReceiverIsSafe(t *testing.T) {
	c := &captureTB{TB: t}
	var nilDisk *hextest.TempDisk

	nilDisk.AssertExists("x")
	nilDisk.AssertMissing("x")
	nilDisk.AssertContents("x", []byte("v"))
	nilDisk.AssertDirectory("x")

	if got := c.errorText(); got != "" {
		t.Errorf("nil receiver reported errors: %s", got)
	}
}
