package command_test

import (
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/cmd/hex/app/command"
)

// TestRoot_buildsWithAllHelpFiles ensures the full command tree can be
// constructed — mustHelp panics if any embedded help file is missing, so
// a clean Root() proves every command's help content is present.
func TestRoot_buildsWithAllHelpFiles(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Root panicked (missing help file?): %v", r)
		}
	}()

	if command.Root(hex.New()) == nil {
		t.Fatal("Root returned nil")
	}
}

// TestRoot_doesNotExposeGeneratedAppKeyCommand proves the hex scaffolding CLI
// never mounts the crypt key command: `key generate` belongs to generated
// applications through hex/crypt/provider.KeyCommand.
func TestRoot_doesNotExposeGeneratedAppKeyCommand(t *testing.T) {
	root := command.Root(hex.New())

	for _, cmd := range root.Commands() {
		if name := strings.Fields(cmd.Use); len(name) > 0 && name[0] == "key" {
			t.Fatalf("hex root exposes generated-app key command: %q", cmd.Use)
		}
	}
}
