package main

import (
	"context"
	"io"
	"testing"

	"github.com/jordanbrauer/hex/examples/widgets/app/command"
)

func TestSeed_commandIsWiredAndRunsDatabaseSeeder(t *testing.T) {
	kernel := bootApp(t)
	repo := widgetRepositoryOf(t, kernel)
	ctx := context.Background()

	before, err := repo.Query(ctx).Count()
	if err != nil {
		t.Fatalf("count widgets before seed: %v", err)
	}

	if before != 0 {
		t.Fatalf("widgets before seed = %d, want 0", before)
	}

	root := command.Root(kernel)
	root.SetArgs([]string{"seed"})
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)

	if err := root.ExecuteContext(ctx); err != nil {
		t.Fatalf("execute seed command: %v", err)
	}

	after, err := repo.Query(ctx).Count()
	if err != nil {
		t.Fatalf("count widgets after seed: %v", err)
	}

	if after != 3 {
		t.Fatalf("widgets after seed = %d, want 3", after)
	}

	drafts, err := repo.Query(ctx).WhereEq("status", "draft").Count()
	if err != nil {
		t.Fatalf("count draft widgets: %v", err)
	}

	published, err := repo.Query(ctx).WhereEq("status", "published").Count()
	if err != nil {
		t.Fatalf("count published widgets: %v", err)
	}

	if drafts != 2 || published != 1 {
		t.Errorf("seeded statuses = %d draft / %d published, want 2/1", drafts, published)
	}
}
