package command_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// retiredCommands are the generator command names TASK-119 retired: `gen-man`
// became `gen man` and `gen-lua` became `gen lua`, with no compatibility alias.
// Nothing in the repository may still tell a contributor or user to run them.
var retiredCommands = []string{"gen" + "-man", "gen" + "-lua"}

// retiredCommandPatterns match a retired name as a standalone token, so
// "regen-manpages" (an Agent Skill name) is not mistaken for the command.
var retiredCommandPatterns = func() []*regexp.Regexp {
	patterns := make([]*regexp.Regexp, 0, len(retiredCommands))
	for _, retired := range retiredCommands {
		patterns = append(patterns, regexp.MustCompile(`(^|[^a-z])`+regexp.QuoteMeta(retired)+`([^a-z]|$)`))
	}

	return patterns
}()

// staleReferenceExemptions maps each file allowed to name a retired command to
// the reason it must: an exempt file is skipped wholesale. Generated
// <pkg>/lua/*.d.tl stubs are skipped separately (sweptFile): their
// `DO NOT EDIT` header is frozen committed output, and rewording it would
// rewrite every stub for no functional gain (gen.GeneratedHeader documents the
// decision).
var staleReferenceExemptions = map[string]string{
	// The frozen header constant, and the comment explaining why it is frozen.
	filepath.Join("gen", "stub.go"): "defines gen.GeneratedHeader",
	// This sweep defines retiredCommands; the CLI tests assert both names are
	// gone, which means naming them.
	filepath.Join("cmd", "hex", "app", "command", "rename_test.go"): "defines retiredCommands",
	filepath.Join("cmd", "hex", "app", "command", "docs_test.go"):   "asserts the retired commands are gone",
}

// staleReferenceSkippedDirs are build output and vendored dependency trees
// that are not part of the reference sweep.
var staleReferenceSkippedDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
	"dist":         true,
	"testdata":     true, // fixtures
}

// staleReferenceSkippedPaths are individual trees excluded because they are
// historical records or generated build output rather than references.
var staleReferenceSkippedPaths = map[string]bool{
	filepath.Join("docs", "adr"): true, // ADRs record decisions as they were made
	"backlog":                    true, // task history intentionally quotes the old names
	"man":                        true, // gitignored roff rendered by pandoc
}

// staleReferenceExtensions is the sweep's file set: prose, docs, workflows,
// generator templates, and Go sources.
var staleReferenceExtensions = map[string]bool{
	".go":   true,
	".md":   true,
	".yml":  true,
	".yaml": true,
	".tmpl": true,
	".sh":   true,
}

// TestRepo_hasNoStaleGeneratorCommandReferences is the reference sweep for the
// rename: it walks the repository and fails on any remaining `gen-man` or
// `gen-lua` mention outside the documented exemptions, so docs, skills, CI,
// recipes, help text, and templates cannot drift back to the retired commands.
func TestRepo_hasNoStaleGeneratorCommandReferences(t *testing.T) {
	err := filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(repoRoot, path)
		if err != nil {
			return err
		}

		if d.IsDir() {
			if staleReferenceSkippedDirs[d.Name()] || staleReferenceSkippedPaths[rel] {
				return fs.SkipDir
			}

			return nil
		}

		if !sweptFile(d.Name()) {
			return nil
		}

		data, err := os.ReadFile(path) //nolint:gosec // G304: path is from a walk of the repo root
		if err != nil {
			return err
		}

		checkForRetiredCommands(t, rel, data)

		return nil
	})
	if err != nil {
		t.Fatalf("walk repository: %v", err)
	}
}

// sweptFile reports whether a file name participates in the reference sweep.
// Generated <pkg>/lua/*.d.tl stubs are excluded: their frozen
// `DO NOT EDIT` header is committed output, not a reference.
func sweptFile(name string) bool {
	return (staleReferenceExtensions[filepath.Ext(name)] || name == "justfile") &&
		!strings.HasSuffix(name, ".d.tl")
}

// checkForRetiredCommands reports every retired-command mention in data,
// skipping exempt files.
func checkForRetiredCommands(t *testing.T, rel string, data []byte) {
	t.Helper()

	if _, exempt := staleReferenceExemptions[rel]; exempt {
		return
	}

	for i, line := range strings.Split(string(data), "\n") {
		for j, pattern := range retiredCommandPatterns {
			if !pattern.MatchString(line) {
				continue
			}

			t.Errorf("%s:%d: stale %q reference: %s", rel, i+1, retiredCommands[j], strings.TrimSpace(line))
		}
	}
}
