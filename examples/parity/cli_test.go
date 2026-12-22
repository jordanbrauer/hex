package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"

	"github.com/jordanbrauer/hex/examples/parity/app/command"
)

func runCLI(t *testing.T, kernel *hex.App, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer

	root := command.Root(kernel)
	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetArgs(args)

	err := root.Execute()

	return out.String(), err
}

func TestCLI_modelProjectionRunsAsSystemAdmin(t *testing.T) {
	kernel := bootApp(t)
	seedApp(t, kernel)

	stdout, err := runCLI(t, kernel, "projects", "index")
	if err != nil {
		t.Fatalf("projects index: %v", err)
	}

	var page struct {
		Items []map[string]any `json:"items"`
		Total int              `json:"total"`
	}
	decodeJSON(t, []byte(stdout), &page)

	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("seeded index = total %d len %d, want 2: %s", page.Total, len(page.Items), stdout)
	}

	stdout, err = runCLI(t, kernel,
		"projects", "store",
		"--id", "cli1",
		"--name", "CLI Project",
		"--status", "active",
		"--description", "created through the model CLI",
	)
	if err != nil {
		t.Fatalf("projects store: %v", err)
	}

	var stored map[string]any
	decodeJSON(t, []byte(stdout), &stored)

	if stored["id"] != "cli1" || stored["name"] != "CLI Project" || stored["status"] != "active" {
		t.Errorf("cli store output = %v", stored)
	}

	stdout, err = runCLI(t, kernel, "projects", "show", "cli1")
	if err != nil {
		t.Fatalf("projects show: %v", err)
	}

	var shown map[string]any
	decodeJSON(t, []byte(stdout), &shown)

	if shown["name"] != "CLI Project" {
		t.Errorf("cli show output = %v", shown)
	}

	_, err = runCLI(t, kernel, "projects", "store", "--id", "bad", "--name", "x", "--status", "active")
	if err == nil {
		t.Fatal("expected CLI validation error")
	}

	if !strings.Contains(err.Error(), "validation failed") {
		t.Errorf("validation error = %v", err)
	}
}
