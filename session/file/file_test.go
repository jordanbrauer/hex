package file_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/session"
	"github.com/jordanbrauer/hex/session/file"
	"github.com/jordanbrauer/hex/session/sessiontest"
)

func TestFileStore_satisfiesSharedContract(t *testing.T) {
	sessiontest.Run(t, func(t *testing.T) session.Store {
		store, err := file.New(file.Options{Dir: filepath.Join(t.TempDir(), "sessions")})
		if err != nil {
			t.Fatalf("file.New: %v", err)
		}

		return store
	})
}

func openStore(t *testing.T, opts file.Options) (*file.Store, string) {
	t.Helper()

	if opts.Dir == "" {
		opts.Dir = filepath.Join(t.TempDir(), "sessions")
	}

	store, err := file.New(opts)
	if err != nil {
		t.Fatalf("file.New: %v", err)
	}

	return store, opts.Dir
}

func newID(t *testing.T) string {
	t.Helper()

	id, err := session.NewID()
	if err != nil {
		t.Fatalf("session.NewID: %v", err)
	}

	return id
}

func sessionFiles(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir(%s): %v", dir, err)
	}

	var names []string

	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".json") {
			names = append(names, entry.Name())
		}
	}

	return names
}

func onlySessionFile(t *testing.T, dir string) string {
	t.Helper()

	names := sessionFiles(t, dir)
	if len(names) != 1 {
		t.Fatalf("session files = %v, want exactly 1", names)
	}

	return filepath.Join(dir, names[0])
}

func TestFileStore_satisfiesCreateLoadSaveDestroyContract(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t, file.Options{})

	manager, err := session.New(store, session.Options{})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := sess.Set("user_id", "9"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := manager.Load(ctx, sess.ID())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got, ok := loaded.Get("user_id"); !ok || got != "9" {
		t.Errorf("Get(user_id) = %v, %v; want 9, true", got, ok)
	}

	record, err := store.Load(ctx, sess.ID())
	if err != nil {
		t.Fatalf("store.Load: %v", err)
	}

	if err := store.Create(ctx, record); !errors.Is(err, session.ErrExists) {
		t.Errorf("duplicate store.Create = %v, want ErrExists", err)
	}

	missingID := newID(t)

	if err := store.Save(ctx, session.Record{ID: missingID, Data: []byte("x")}); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("store.Save(missing) = %v, want ErrNotFound", err)
	}

	if _, err := store.Load(ctx, missingID); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("store.Load(missing) = %v, want ErrNotFound", err)
	}

	if err := store.Destroy(ctx, missingID); err != nil {
		t.Errorf("store.Destroy(missing) = %v, want nil", err)
	}

	if err := manager.Destroy(ctx, sess.ID()); err != nil {
		t.Fatalf("manager.Destroy: %v", err)
	}

	if _, err := store.Load(ctx, sess.ID()); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("store.Load(destroyed) = %v, want ErrNotFound", err)
	}
}

func TestFileStore_enforcesDirectoryAndFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits are not meaningful on Windows")
	}

	ctx := context.Background()
	store, dir := openStore(t, file.Options{})

	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}

	if got := dirInfo.Mode().Perm(); got != 0o700 {
		t.Errorf("dir mode = %o, want 700", got)
	}

	manager, err := session.New(store, session.Options{})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	path := onlySessionFile(t, dir)
	fileInfo, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat session file: %v", err)
	}

	if got := fileInfo.Mode().Perm(); got != 0o600 {
		t.Errorf("file mode = %o, want 600", got)
	}

	if err := sess.Set("k", "v"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("Save: %v", err)
	}

	fileInfo, err = os.Stat(path)
	if err != nil {
		t.Fatalf("stat session file after save: %v", err)
	}

	if got := fileInfo.Mode().Perm(); got != 0o600 {
		t.Errorf("file mode after save = %o, want 600", got)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".tmp-") {
			t.Errorf("leftover temp file %q after save", entry.Name())
		}
	}
}

//nolint:gocognit // concurrent reader/writer orchestration asserts independent failure paths.
func TestFileStore_atomicWritesSurviveConcurrentLoadSaveAndRace(t *testing.T) {
	ctx := context.Background()
	store, dir := openStore(t, file.Options{})

	manager, err := session.New(store, session.Options{})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := sess.Set("counter", "seed"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("Save: %v", err)
	}

	var wg sync.WaitGroup

	errs := make(chan error, 32)

	for reader := 0; reader < 8; reader++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for i := 0; i < 100; i++ {
				loaded, err := manager.Load(ctx, sess.ID())
				if err != nil {
					errs <- fmt.Errorf("load: %w", err)

					return
				}

				if value, ok := loaded.Get("counter"); ok {
					if _, isString := value.(string); !isString {
						errs <- fmt.Errorf("counter has non-string value %T", value)

						return
					}
				}
			}
		}()
	}

	wg.Add(1)

	go func() {
		defer wg.Done()

		for i := 0; i < 100; i++ {
			loaded, err := manager.Load(ctx, sess.ID())
			if err != nil {
				errs <- fmt.Errorf("writer load: %w", err)

				return
			}

			if err := loaded.Set("counter", fmt.Sprintf("v-%d", i)); err != nil {
				errs <- fmt.Errorf("writer set: %w", err)

				return
			}

			if err := manager.Save(ctx, loaded); err != nil {
				errs <- fmt.Errorf("writer save: %w", err)

				return
			}
		}
	}()

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Error(err)
	}

	if names := sessionFiles(t, dir); len(names) != 1 {
		t.Errorf("session files = %v, want one record", names)
	}
}

func TestFileStore_gcRemovesExpiredIdleAndCorruptFilesLeavingUnknownFiles(t *testing.T) {
	ctx := context.Background()
	store, dir := openStore(t, file.Options{})
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	activeID := newID(t)
	expiredID := newID(t)
	idleID := newID(t)
	corruptID := newID(t)

	create := func(id string, lastSeen, expires time.Time) {
		t.Helper()

		if err := store.Create(ctx, session.Record{
			ID:         id,
			Data:       []byte("opaque"),
			CreatedAt:  now.Add(-time.Hour),
			LastSeenAt: lastSeen,
			ExpiresAt:  expires,
		}); err != nil {
			t.Fatalf("store.Create: %v", err)
		}
	}

	create(activeID, now, now.Add(time.Hour))
	create(expiredID, now, now.Add(-time.Second))
	create(idleID, now.Add(-20*time.Minute), now.Add(time.Hour))

	before := map[string]bool{}
	for _, name := range sessionFiles(t, dir) {
		before[name] = true
	}

	create(corruptID, now, now.Add(time.Hour))

	corruptPath := ""

	for _, name := range sessionFiles(t, dir) {
		if !before[name] {
			corruptPath = filepath.Join(dir, name)
		}
	}

	if corruptPath == "" {
		t.Fatal("could not identify corrupt session file")
	}

	if err := os.WriteFile(corruptPath, []byte("{broken"), 0o600); err != nil {
		t.Fatalf("corrupt file: %v", err)
	}

	if _, err := store.Load(ctx, corruptID); !errors.Is(err, session.ErrCorrupt) {
		t.Errorf("Load(corrupt) = %v, want ErrCorrupt", err)
	}

	unknownPath := filepath.Join(dir, "README.txt")
	if err := os.WriteFile(unknownPath, []byte("keep me"), 0o600); err != nil {
		t.Fatalf("write unknown file: %v", err)
	}

	removed, err := store.GC(ctx, now, 10*time.Minute)
	if err != nil {
		t.Fatalf("GC: %v", err)
	}

	if removed != 3 {
		t.Errorf("GC removed = %d, want 3 (expired, idle, corrupt)", removed)
	}

	if record, err := store.Load(ctx, activeID); err != nil || record.ID != activeID {
		t.Errorf("Load(active) = %+v, %v; want active record", record, err)
	}

	for _, id := range []string{expiredID, idleID, corruptID} {
		if _, err := store.Load(ctx, id); !errors.Is(err, session.ErrNotFound) {
			t.Errorf("Load(%s) after GC = %v, want ErrNotFound", id, err)
		}
	}

	if _, err := os.Stat(unknownPath); err != nil {
		t.Errorf("unknown file was removed or unreadable: %v", err)
	}
}

func TestFileStore_rejectsInvalidIDsSymlinksAndTraversal(t *testing.T) {
	ctx := context.Background()
	store, dir := openStore(t, file.Options{})

	for _, id := range []string{"", "../escape", "../../etc/passwd", "short"} {
		if _, err := store.Load(ctx, id); !errors.Is(err, session.ErrInvalidID) {
			t.Errorf("Load(%q) = %v, want ErrInvalidID", id, err)
		}

		if err := store.Create(ctx, session.Record{ID: id, Data: []byte("x")}); !errors.Is(err, session.ErrInvalidID) {
			t.Errorf("Create(%q) = %v, want ErrInvalidID", id, err)
		}
	}

	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("path traversal created a file outside the store: %v", err)
	}

	id := newID(t)
	now := time.Now().UTC()

	if err := store.Create(ctx, session.Record{
		ID:         id,
		Data:       []byte("opaque"),
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(time.Hour),
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	path := onlySessionFile(t, dir)
	outside := filepath.Join(t.TempDir(), "outside.txt")

	if err := os.WriteFile(outside, []byte("outside-secret"), 0o600); err != nil {
		t.Fatalf("write outside file: %v", err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatalf("remove session file: %v", err)
	}

	if err := os.Symlink(outside, path); err != nil {
		t.Fatalf("symlink session file: %v", err)
	}

	if record, err := store.Load(ctx, id); !errors.Is(err, session.ErrCorrupt) {
		t.Errorf("Load(symlink) = %+v, %v; want ErrCorrupt", record, err)
	}

	if err := store.Save(ctx, session.Record{ID: id, Data: []byte("x")}); !errors.Is(err, session.ErrCorrupt) {
		t.Errorf("Save(symlink) = %v, want ErrCorrupt", err)
	}

	if err := store.Destroy(ctx, id); err != nil {
		t.Fatalf("Destroy(symlink): %v", err)
	}

	if data, err := os.ReadFile(outside); err != nil || string(data) != "outside-secret" { //nolint:gosec // G304: test-created temp path
		t.Errorf("outside symlink target changed: %q, %v", data, err)
	}

	realDir := filepath.Join(t.TempDir(), "real")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatalf("mkdir real dir: %v", err)
	}

	linkDir := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatalf("symlink dir: %v", err)
	}

	if _, err := file.New(file.Options{Dir: linkDir}); !errors.Is(err, session.ErrInvalidConfig) {
		t.Errorf("file.New(symlinked dir) = %v, want ErrInvalidConfig", err)
	}
}

func TestFileStore_enforcesConfiguredSizeLimit(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "sessions")
	bigStore, err := file.New(file.Options{Dir: dir, MaxBytes: 1024})
	if err != nil {
		t.Fatalf("file.New(big): %v", err)
	}

	id := newID(t)
	now := time.Now().UTC()
	record := session.Record{
		ID:         id,
		Data:       []byte(strings.Repeat("x", 200)),
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(time.Hour),
	}

	if err := bigStore.Create(ctx, record); err != nil {
		t.Fatalf("Create within limit: %v", err)
	}

	smallStore, err := file.New(file.Options{Dir: dir, MaxBytes: 64})
	if err != nil {
		t.Fatalf("file.New(small): %v", err)
	}

	if _, err := smallStore.Load(ctx, id); !errors.Is(err, session.ErrTooLarge) {
		t.Errorf("Load oversized file = %v, want ErrTooLarge", err)
	}

	if err := smallStore.Save(ctx, record); !errors.Is(err, session.ErrTooLarge) {
		t.Errorf("Save oversized record = %v, want ErrTooLarge", err)
	}

	newRecord := session.Record{
		ID:         newID(t),
		Data:       []byte(strings.Repeat("y", 200)),
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(time.Hour),
	}

	if err := smallStore.Create(ctx, newRecord); !errors.Is(err, session.ErrTooLarge) {
		t.Errorf("Create oversized record = %v, want ErrTooLarge", err)
	}

	if _, err := file.New(file.Options{Dir: dir, MaxBytes: -1}); !errors.Is(err, session.ErrInvalidConfig) {
		t.Errorf("file.New(negative max) = %v, want ErrInvalidConfig", err)
	}
}
