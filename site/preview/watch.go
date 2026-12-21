package preview

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	hexlog "github.com/jordanbrauer/hex/log"
)

const (
	// watchInterval is how often the watcher scans the profile source roots'
	// modification times.
	watchInterval = 500 * time.Millisecond

	// watchDebounce is the quiet period an edit burst must be followed by
	// before a rebuild starts, so saving several files in quick succession
	// coalesces into one rebuild.
	watchDebounce = 300 * time.Millisecond

	// watchMaxWait caps how long a burst may defer the rebuild: continuous
	// edits still rebuild at least this often.
	watchMaxWait = 2 * time.Second
)

// fileState is the file metadata the watcher compares. Size catches
// same-timestamp rewrites on coarse-grained filesystems.
type fileState struct {
	mod  time.Time
	size int64
}

// watch polls the profile source roots and calls reload whenever a file's
// mtime or size changes, debouncing editor save bursts into one rebuild. It
// blocks until ctx is cancelled.
//
// roots is read on every poll so a reload that changes the profile's theme or
// assets layout updates what is watched. reload returns the rebuilt site's
// entry count for logging. A failed reload is logged and the previous site
// keeps serving; the watcher stays alive and retries on the next change.
func watch(ctx context.Context, roots func() []string, reload func(context.Context) (int, error)) {
	prev, err := scanSources(roots())
	if err != nil {
		hexlog.Warn("site: watch scan", "dirs", roots(), "error", err)
	}

	watchFrom(ctx, roots, reload, prev)
}

// watchFrom runs the watcher from an already-captured baseline so startup can
// snapshot the source tree before the preview begins serving requests.
func watchFrom(ctx context.Context, roots func() []string, reload func(context.Context) (int, error), prev map[string]fileState) {
	ticker := time.NewTicker(watchInterval)
	defer ticker.Stop()

	state := &watcher{pending: map[string]struct{}{}}

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			cur, err := scanSources(roots())
			if err != nil {
				hexlog.Error("site: watch scan", "dirs", roots(), "error", err)

				continue
			}

			state.add(changedFiles(prev, cur), now)
			prev = cur

			if !state.ready(now) {
				continue
			}

			files := state.take()

			entries, err := reload(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return
				}

				report := hexlog.NewErrorReport(ctx, err)
				report.LogMessage = "site: rebuild failed; serving the previous site"
				report.Operation = "site.reload"
				report.Cause = err
				hexlog.ReportError(ctx, report)

				continue
			}

			hexlog.Info("site: rebuilt", "files", files, "entries", entries)
		}
	}
}

// watcher tracks pending file changes between polls so an editor save burst
// debounces into one rebuild.
type watcher struct {
	pending     map[string]struct{}
	firstChange time.Time
	lastChange  time.Time
}

// add folds one poll's changed files into the pending set.
func (w *watcher) add(changed map[string]struct{}, now time.Time) {
	if len(changed) == 0 {
		return
	}

	if len(w.pending) == 0 {
		w.firstChange = now
	}

	w.lastChange = now

	for path := range changed {
		w.pending[path] = struct{}{}
	}
}

// ready reports whether the pending changes have settled, or the burst has
// outlived watchMaxWait and must rebuild anyway. An empty set is never ready.
func (w *watcher) ready(now time.Time) bool {
	if len(w.pending) == 0 {
		return false
	}

	settled := now.Sub(w.lastChange) >= watchDebounce

	return settled || now.Sub(w.firstChange) >= watchMaxWait
}

// take drains the pending set and returns how many files changed.
func (w *watcher) take() int {
	files := len(w.pending)
	w.pending = map[string]struct{}{}

	return files
}

// scanSources fingerprints every file under the profile's source roots
// (content pages, site.toml, scripts, theme templates/assets, and the
// project frontend), matching the inputs profile resolution and site.Build
// read. A missing root is skipped so an unbuilt frontend does not break the
// watcher.
func scanSources(roots []string) (map[string]fileState, error) {
	files := map[string]fileState{}

	for _, root := range roots {
		if root == "" {
			continue
		}

		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}

				return err
			}

			if d.IsDir() {
				return nil
			}

			info, err := d.Info()
			if err != nil {
				return err
			}

			files[path] = fileState{mod: info.ModTime(), size: info.Size()}

			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	return files, nil
}

// changedFiles returns the paths that appeared, vanished, or changed between
// two scans.
func changedFiles(prev, cur map[string]fileState) map[string]struct{} {
	changed := map[string]struct{}{}

	for path, state := range cur {
		if before, ok := prev[path]; !ok || before != state {
			changed[path] = struct{}{}
		}
	}

	for path := range prev {
		if _, ok := cur[path]; !ok {
			changed[path] = struct{}{}
		}
	}

	return changed
}
