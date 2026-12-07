package main

import (
	"os"
	"testing"
)

// TestRun_helpReturnsZero boots the CLI kernel, runs a command that
// returns without touching the filesystem, and smoke-tests the run()
// path end to end (it would catch a panic while booting or shutting
// providers down; it does not by itself prove Shutdown ran).
func TestRun_helpReturnsZeroExercisingShutdown(t *testing.T) {
	old := os.Args
	t.Cleanup(func() { os.Args = old })

	os.Args = []string{"hex", "--help"}

	if got := run(); got != 0 {
		t.Errorf("run() = %d, want 0", got)
	}
}
