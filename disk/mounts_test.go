package disk_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/jordanbrauer/hex/disk"
)

// stubDisk is a Disk identity used to prove which mount a reference resolved
// to. Only the pointer is significant, so every operation is inherited from
// the nil embedded interface and would panic if a test called it.
type stubDisk struct {
	disk.Disk
	label string
}

// newMounts returns a resolver over two stub mounts — a local "uploads" disk
// (default) and an s3 "media" disk — so DSN selection is observable without
// touching a filesystem.
func newMounts(t *testing.T) (*disk.Mounts, *stubDisk, *stubDisk) {
	t.Helper()

	uploads := &stubDisk{label: "uploads"}
	media := &stubDisk{label: "media"}

	mounts, err := disk.NewMounts("uploads",
		disk.Mount{Name: "uploads", Driver: "local", Disk: uploads},
		disk.Mount{Name: "media", Driver: "s3", Disk: media},
	)
	if err != nil {
		t.Fatalf("NewMounts: %v", err)
	}

	return mounts, uploads, media
}

func TestNewMounts_rejectsInvalidConfiguration(t *testing.T) {
	backend := &stubDisk{label: "backend"}

	tests := map[string]struct {
		defaultName string
		mounts      []disk.Mount
		want        string
	}{
		"no default name": {
			mounts: []disk.Mount{{Name: "uploads", Driver: "local", Disk: backend}},
			want:   "default name is required",
		},
		"mount without a name": {
			defaultName: "uploads",
			mounts:      []disk.Mount{{Driver: "local", Disk: backend}},
			want:        "has no name",
		},
		"mount without a driver": {
			defaultName: "uploads",
			mounts:      []disk.Mount{{Name: "uploads", Disk: backend}},
			want:        "has no driver",
		},
		"mount without a disk": {
			defaultName: "uploads",
			mounts:      []disk.Mount{{Name: "uploads", Driver: "local"}},
			want:        "has no disk",
		},
		"duplicate mount": {
			defaultName: "uploads",
			mounts: []disk.Mount{
				{Name: "uploads", Driver: "local", Disk: backend},
				{Name: "uploads", Driver: "s3", Disk: backend},
			},
			want: "configured twice",
		},
		"default is not configured": {
			defaultName: "media",
			mounts:      []disk.Mount{{Name: "uploads", Driver: "local", Disk: backend}},
			want:        "is not a configured mount",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := disk.NewMounts(tt.defaultName, tt.mounts...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("NewMounts error = %v, want one containing %q", err, tt.want)
			}
		})
	}
}

func TestMounts_defaultAndDiskSelectConfiguredMounts(t *testing.T) {
	mounts, uploads, media := newMounts(t)

	if got := mounts.Default(); got != uploads {
		t.Errorf("Default() = %v, want the default uploads disk", got)
	}

	got, err := mounts.Disk("media")
	if err != nil {
		t.Fatalf("Disk(media): %v", err)
	}

	if got != media {
		t.Errorf("Disk(media) = %v, want the media disk", got)
	}

	if _, err := mounts.Disk("nope"); !errors.Is(err, disk.ErrUnknownMount) {
		t.Errorf("Disk(nope) error = %v, want disk.ErrUnknownMount", err)
	}

	// An empty name is not an alias for the default: named access must be
	// explicit, or a typo would silently write to the wrong disk.
	if _, err := mounts.Disk(""); !errors.Is(err, disk.ErrUnknownMount) {
		t.Errorf("Disk(\"\") error = %v, want disk.ErrUnknownMount", err)
	}
}

func TestMounts_resolveSelectsDiskAndCleansPath(t *testing.T) {
	mounts, uploads, media := newMounts(t)

	tests := map[string]struct {
		ref      string
		wantDisk *stubDisk
		wantPath string
	}{
		"s3 dsn":                {"s3://media/avatars/42.png", media, "avatars/42.png"},
		"local dsn":             {"local://uploads/backup.zip", uploads, "backup.zip"},
		"scheme case folding":   {"LOCAL://uploads/backup.zip", uploads, "backup.zip"},
		"plain path on default": {"notes/hello.txt", uploads, "notes/hello.txt"},
		"plain path is cleaned": {"notes//hello.txt", uploads, "notes/hello.txt"},
		"dot segment":           {"s3://media/./avatars/42.png", media, "avatars/42.png"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			gotDisk, gotPath, err := mounts.Resolve(tt.ref)
			if err != nil {
				t.Fatalf("Resolve(%q): %v", tt.ref, err)
			}

			if gotDisk != tt.wantDisk {
				t.Errorf("Resolve(%q) disk = %v, want %v", tt.ref, gotDisk, tt.wantDisk)
			}

			if gotPath != tt.wantPath {
				t.Errorf("Resolve(%q) path = %q, want %q", tt.ref, gotPath, tt.wantPath)
			}
		})
	}
}

func TestMounts_resolveRejectsUnknownAndMismatchedMounts(t *testing.T) {
	mounts, _, _ := newMounts(t)

	tests := map[string]struct {
		ref  string
		want error
	}{
		"unknown mount":      {"s3://archive/backup.zip", disk.ErrUnknownMount},
		"missing mount name": {"s3:///backup.zip", disk.ErrUnknownMount},
		"scheme mismatch":    {"local://media/avatars/42.png", disk.ErrDriverMismatch},
		"unknown scheme":     {"gcs://media/avatars/42.png", disk.ErrDriverMismatch},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, _, err := mounts.Resolve(tt.ref)

			if tt.want == nil {
				if err != nil {
					t.Fatalf("Resolve(%q) = %v, want success", tt.ref, err)
				}

				return
			}

			if !errors.Is(err, tt.want) {
				t.Errorf("Resolve(%q) error = %v, want %v", tt.ref, err, tt.want)
			}
		})
	}
}

func TestMounts_resolveRejectsEscapingPaths(t *testing.T) {
	mounts, _, _ := newMounts(t)

	refs := []string{
		"../escape.txt",
		"/etc/passwd",
		"local://uploads/../escape.txt",
		"local://uploads//etc/passwd",
		"s3://media/avatars/../../etc/passwd",
		"local://uploads/",
		"",
	}

	for _, ref := range refs {
		t.Run(ref, func(t *testing.T) {
			gotDisk, gotPath, err := mounts.Resolve(ref)
			if !errors.Is(err, disk.ErrInvalidPath) {
				t.Fatalf("Resolve(%q) error = %v, want disk.ErrInvalidPath", ref, err)
			}

			if gotDisk != nil || gotPath != "" {
				t.Errorf("Resolve(%q) = (%v, %q) on failure, want (nil, \"\")", ref, gotDisk, gotPath)
			}
		})
	}
}

func TestMounts_nilResolverReportsNoMounts(t *testing.T) {
	var mounts *disk.Mounts

	if got := mounts.Default(); got != nil {
		t.Errorf("nil Default() = %v, want nil", got)
	}

	if _, err := mounts.Disk("media"); err == nil || !strings.Contains(err.Error(), "no mounts configured") {
		t.Errorf("nil Disk error = %v, want no-mounts error", err)
	}

	if _, _, err := mounts.Resolve("notes/hello.txt"); err == nil || !strings.Contains(err.Error(), "no mounts configured") {
		t.Errorf("nil Resolve error = %v, want no-mounts error", err)
	}

	zero := &disk.Mounts{}
	if _, _, err := zero.Resolve("notes/hello.txt"); err == nil || !strings.Contains(err.Error(), "no default mount") {
		t.Errorf("zero-value Resolve error = %v, want no-default error", err)
	}
}

func TestMounts_resolveIsSafeForConcurrentUse(t *testing.T) {
	mounts, _, media := newMounts(t)

	var wg sync.WaitGroup

	for range 8 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for range 100 {
				gotDisk, gotPath, err := mounts.Resolve("s3://media/avatars/42.png")
				if err != nil || gotDisk != media || gotPath != "avatars/42.png" {
					t.Errorf("Resolve = (%v, %q, %v), want the media disk and avatars/42.png", gotDisk, gotPath, err)

					return
				}
			}
		}()
	}

	wg.Wait()
}
