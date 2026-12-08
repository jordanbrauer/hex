package make_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/domain"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

// TestMakeDomain_writesTheDomainPackage proves one invocation emits the full
// four-file domain package with the normalised package/type names.
func TestMakeDomain_writesTheDomainPackage(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	if _, err := runCmd(t, domain.New(newApp(t)), "user-account"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertAdded(t, dir, before,
		"domain/useraccount/useraccount.go",
		"domain/useraccount/repository.go",
		"domain/useraccount/service.go",
		"domain/useraccount/errors.go",
	)

	want := map[string][]string{
		"domain/useraccount/useraccount.go": {
			"package useraccount",
			"type UserAccount struct",
			"func New(id string) *UserAccount",
		},
		"domain/useraccount/repository.go": {
			"type Repository interface",
			"Store(ctx context.Context, useraccount *UserAccount) error",
		},
		"domain/useraccount/service.go": {
			"func NewService(repo Repository) *Service",
			"func (s *Service) List(ctx context.Context) ([]*UserAccount, error)",
		},
		"domain/useraccount/errors.go": {
			"ErrNotFound = hexerrors.New",
			"ErrConflict = hexerrors.New",
		},
	}

	for rel, wants := range want {
		src := mustRead(t, dir, rel)
		mustContain(t, rel, src, wants...)

		// The domain generator wires nothing; the old template promised a
		// `// hex:repl` insertion this generator never performs.
		mustNotContain(t, rel, src, "hex:repl")
	}
}

// TestMakeDomain_refusesToOverwriteWithoutForce proves an existing domain file
// blocks the whole generation (nothing else is rewritten) unless --force is
// passed.
func TestMakeDomain_refusesToOverwriteWithoutForce(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, domain.New(newApp(t)), "user"); err != nil {
		t.Fatalf("first run: %v", err)
	}

	const edit = "// edited by the developer\n"
	appendFile(t, filepath.Join(dir, "domain/user/user.go"), edit)

	before := tree(t, dir)

	_, err := runCmd(t, domain.New(newApp(t)), "user")
	if !errors.Is(err, generator.ErrTargetExists) {
		t.Fatalf("unforced rerun = %v, want generator.ErrTargetExists", err)
	}

	assertTreeUnchanged(t, dir, before)

	if _, err := runCmd(t, domain.New(newApp(t)), "user", "--force"); err != nil {
		t.Fatalf("forced rerun: %v", err)
	}

	mustNotContain(t, "domain/user/user.go", mustRead(t, dir, "domain/user/user.go"), edit)
}
