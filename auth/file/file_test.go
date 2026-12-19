package file_test

import (
	"context"
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"golang.org/x/crypto/bcrypt"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/auth/file"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/hash"
)

//go:embed testdata
var testdataFS embed.FS

const (
	argonPassword  = "argon-secret"
	bcryptPassword = "bcrypt-secret"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := testdataFS.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return data
}

func TestFrom_loadersShareParsingAndVerification(t *testing.T) {
	data := fixture(t, "users.htpasswd")
	ctx := context.Background()

	loaders := []struct {
		name  string
		build func() (*file.Provider, error)
	}{
		{"string", func() (*file.Provider, error) { return file.FromString(string(data)) }},
		{"bytes", func() (*file.Provider, error) { return file.FromBytes(data) }},
		{"reader", func() (*file.Provider, error) { return file.FromReader(strings.NewReader(string(data))) }},
		{"fs", func() (*file.Provider, error) {
			return file.FromFS(fstest.MapFS{"users.htpasswd": {Data: data}}, "users.htpasswd")
		}},
	}

	for _, loader := range loaders {
		t.Run(loader.name, func(t *testing.T) {
			provider, err := loader.build()
			if err != nil {
				t.Fatalf("load: %v", err)
			}

			user, principal, err := provider.Authenticate(ctx, "alice", argonPassword)
			if err != nil {
				t.Fatalf("Authenticate(alice argon2id): %v", err)
			}

			if user.Username != "alice" || principal.ID != "alice" || !principal.IsUser() {
				t.Fatalf("alice identity = %+v/%+v", user, principal)
			}

			user, principal, err = provider.Authenticate(ctx, "bob", bcryptPassword)
			if err != nil {
				t.Fatalf("Authenticate(bob bcrypt): %v", err)
			}

			if user.Username != "bob" || principal.ID != "bob" {
				t.Fatalf("bob identity = %+v/%+v", user, principal)
			}

			looked, lookedPrincipal, err := provider.FindByID(ctx, "alice")
			if err != nil || looked.Username != "alice" || lookedPrincipal.ID != "alice" {
				t.Fatalf("FindByID(alice) = %+v/%+v/%v", looked, lookedPrincipal, err)
			}
		})
	}
}

func TestFromPath_loadsSecureFileAndRejectsInsecureSources(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission and symlink semantics")
	}

	dir := t.TempDir()
	good := filepath.Join(dir, "users.htpasswd")

	if err := os.WriteFile(good, fixture(t, "users.htpasswd"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	provider, err := file.FromPath(good)
	if err != nil {
		t.Fatalf("FromPath(0600): %v", err)
	}

	if _, _, err := provider.Authenticate(context.Background(), "alice", argonPassword); err != nil {
		t.Fatalf("Authenticate: %v", err)
	}

	open := filepath.Join(dir, "open.htpasswd")
	if err := os.WriteFile(open, fixture(t, "users.htpasswd"), 0o644); err != nil { //nolint:gosec // G306: intentionally insecure fixture to assert rejection.
		t.Fatalf("write open file: %v", err)
	}

	if _, err := file.FromPath(open); !errors.Is(err, file.ErrInsecurePermissions) {
		t.Errorf("FromPath(0644) = %v, want ErrInsecurePermissions", err)
	}

	link := filepath.Join(dir, "link.htpasswd")
	if err := os.Symlink(good, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	if _, err := file.FromPath(link); !errors.Is(err, file.ErrInsecurePermissions) {
		t.Errorf("FromPath(symlink) = %v, want ErrInsecurePermissions", err)
	}

	if _, err := file.FromPath(dir); !errors.Is(err, file.ErrInsecurePermissions) {
		t.Errorf("FromPath(directory) = %v, want ErrInsecurePermissions", err)
	}
}

func TestAuthenticate_rejectsWrongCredentialsWithGenericError(t *testing.T) {
	provider, err := file.FromString(string(fixture(t, "users.htpasswd")))
	if err != nil {
		t.Fatalf("FromString: %v", err)
	}

	ctx := context.Background()

	cases := []struct {
		name       string
		identifier string
		password   string
	}{
		{"wrong password", "alice", "wrong"},
		{"missing user", "nobody", "secret"},
		{"empty password", "alice", ""},
		{"bcrypt wrong", "bob", "wrong"},
	}

	var first *errors.Error
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := provider.Authenticate(ctx, tc.identifier, tc.password)
			if !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("Authenticate = %v, want ErrInvalidCredentials", err)
			}

			if errors.KindOf(err) != errors.KindUnauthorized || errors.CodeOf(err) != errors.CodeUnauthorized {
				t.Fatalf("Authenticate kind/code = %v/%v, want unauthorized", errors.KindOf(err), errors.CodeOf(err))
			}

			if strings.Contains(err.Error(), tc.password) && tc.password != "" {
				t.Fatalf("error leaked password: %v", err)
			}

			if e, ok := err.(*errors.Error); ok {
				if first == nil {
					first = e
				} else if first.Error() != e.Error() || errors.CodeOf(e) != errors.CodeOf(first) {
					t.Fatalf("enumeration: missing and wrong credential errors differ: %q vs %q", e.Error(), first.Error())
				}
			}
		})
	}

	if _, _, err := provider.FindByID(ctx, "missing"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("FindByID(missing) = %v, want ErrInvalidCredentials", err)
	}
}

func TestLoad_rejectsMalformedEntriesDuplicateUsersAndBadHashes(t *testing.T) {
	cases := []struct {
		name    string
		fixture string
		want    error
	}{
		{"malformed line", "malformed.htpasswd", file.ErrMalformedEntry},
		{"duplicate user", "duplicate.htpasswd", file.ErrDuplicateUser},
		{"unknown hash", "invalid_hash.htpasswd", file.ErrInvalidHash},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := file.FromString(string(fixture(t, tc.fixture)))
			if !errors.Is(err, tc.want) {
				t.Fatalf("load = %v, want %v", err, tc.want)
			}

			if strings.Contains(err.Error(), "plaintext-password") {
				t.Fatalf("error leaked input: %v", err)
			}
		})
	}

	for name, data := range map[string]string{
		"empty username": ":" + "$2a$04$Y5pPJTSt8MxCHMwJ8o6/wua8vFbSnsCmfLC395euyKPJoVm5k/h62",
		"empty hash":     "alice:",
		"control user":   "al\x00ice:$2a$04$Y5pPJTSt8MxCHMwJ8o6/wua8vFbSnsCmfLC395euyKPJoVm5k/h62",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := file.FromString(data); !errors.Is(err, file.ErrMalformedEntry) {
				t.Fatalf("load = %v, want ErrMalformedEntry", err)
			}
		})
	}
}

func TestLoad_rejectsMalformedBcryptAndArgon2idHashes(t *testing.T) {
	validArgon := "$argon2id$v=19$m=19456,t=2,p=1$0534EI+BCS05j7Nkj7JpyQ$f8dhdX2m+5Rg2p5fA3YUoZQicc0JuqgvbZgKZ+/t7v4"
	cases := map[string]string{
		"malformed bcrypt":       "alice:$2b$04$short",
		"unsupported argon ver":  "alice:" + strings.Replace(validArgon, "$v=19$", "$v=99$", 1),
		"trailing argon param":   "alice:" + strings.Replace(validArgon, "p=1$", "p=1x$", 1),
		"unbounded argon memory": "alice:" + strings.Replace(validArgon, "m=19456", "m=4294967295", 1),
		"empty argon key":        "alice:$argon2id$v=19$m=19456,t=2,p=1$0534EI+BCS05j7Nkj7JpyQ$",
	}

	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := file.FromString(data); !errors.Is(err, file.ErrInvalidHash) {
				t.Fatalf("load = %v, want ErrInvalidHash", err)
			}
		})
	}
}

func TestFrom_emptyAndCommentOnlySourcesLoadNoUsers(t *testing.T) {
	for name, data := range map[string]string{
		"empty":        "",
		"comment only": "# users are added later\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			provider, err := file.FromString(data)
			if err != nil {
				t.Fatalf("FromString: %v", err)
			}

			if _, _, err := provider.Authenticate(context.Background(), "alice", "secret"); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("Authenticate(empty source) = %v, want ErrInvalidCredentials", err)
			}
		})
	}
}

func TestLoad_rejectsInvalidConfigAndOversizedSources(t *testing.T) {
	if _, err := file.FromBytes(nil, file.WithMaxBytes(-1)); !errors.Is(err, file.ErrInvalidConfig) {
		t.Errorf("negative max bytes = %v, want ErrInvalidConfig", err)
	}

	if _, err := file.FromFS(nil, "users.htpasswd"); !errors.Is(err, file.ErrInvalidConfig) {
		t.Errorf("FromFS(nil) = %v, want ErrInvalidConfig", err)
	}

	if _, err := file.FromFS(fstest.MapFS{}, ""); !errors.Is(err, file.ErrInvalidConfig) {
		t.Errorf("FromFS(empty path) = %v, want ErrInvalidConfig", err)
	}

	if _, err := file.FromReader(nil); !errors.Is(err, file.ErrInvalidConfig) {
		t.Errorf("FromReader(nil) = %v, want ErrInvalidConfig", err)
	}

	if _, err := file.FromString(strings.Repeat("x", 10), file.WithMaxBytes(4)); !errors.Is(err, file.ErrTooLarge) {
		t.Errorf("oversized string = %v, want ErrTooLarge", err)
	}
}

func TestProvider_ignoresCommentsAndBlankLinesAndSupportsRoles(t *testing.T) {
	provider, err := file.FromString(string(fixture(t, "users.htpasswd")), file.WithRoles(map[string][]string{
		"alice": {"admin", "editor"},
	}))
	if err != nil {
		t.Fatalf("FromString: %v", err)
	}

	_, principal, err := provider.Authenticate(context.Background(), "alice", argonPassword)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}

	if !principal.HasAllRoles("admin", "editor") {
		t.Fatalf("roles = %v, want admin+editor", principal.Roles)
	}

	_, bob, err := provider.Authenticate(context.Background(), "bob", bcryptPassword)
	if err != nil {
		t.Fatalf("Authenticate(bob): %v", err)
	}

	if len(bob.Roles) != 0 {
		t.Fatalf("bob roles = %v, want none", bob.Roles)
	}
}

func TestSetPasswordHash_readOnlySourcesRejectWrites(t *testing.T) {
	ctx := context.Background()
	encoded, err := hash.HashPassword("new-secret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	providers := map[string]*file.Provider{}
	fromString, err := file.FromString(string(fixture(t, "users.htpasswd")))
	if err != nil {
		t.Fatalf("FromString: %v", err)
	}
	providers["string"] = fromString

	fromFS, err := file.FromFS(fstest.MapFS{"users.htpasswd": {Data: fixture(t, "users.htpasswd")}}, "users.htpasswd")
	if err != nil {
		t.Fatalf("FromFS: %v", err)
	}
	providers["fs"] = fromFS

	fromBytes, err := file.FromBytes(fixture(t, "users.htpasswd"))
	if err != nil {
		t.Fatalf("FromBytes: %v", err)
	}
	providers["bytes"] = fromBytes

	fromReader, err := file.FromReader(strings.NewReader(string(fixture(t, "users.htpasswd"))))
	if err != nil {
		t.Fatalf("FromReader: %v", err)
	}
	providers["reader"] = fromReader

	for name, provider := range providers {
		t.Run(name, func(t *testing.T) {
			if err := provider.SetPasswordHash(ctx, "alice", encoded); !errors.Is(err, file.ErrReadOnly) {
				t.Fatalf("SetPasswordHash = %v, want ErrReadOnly", err)
			}
		})
	}

	if err := fromString.SetPasswordHash(ctx, "alice", "plaintext"); !errors.Is(err, file.ErrInvalidHash) {
		t.Errorf("SetPasswordHash(plaintext) = %v, want ErrInvalidHash", err)
	}

	for _, username := range []string{"", "bad:name", "#bob", "bob ", " bob", "   ", "b ob", "bob\t"} {
		if err := fromString.SetPasswordHash(ctx, username, encoded); !errors.Is(err, file.ErrInvalidUser) {
			t.Errorf("SetPasswordHash(%q) = %v, want ErrInvalidUser", username, err)
		}
	}
}

func TestSetPasswordHash_pathProviderUpdatesAtomicallyWithSecurePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission semantics")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "users.htpasswd")

	if err := os.WriteFile(path, fixture(t, "users.htpasswd"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	provider, err := file.FromPath(path)
	if err != nil {
		t.Fatalf("FromPath: %v", err)
	}

	ctx := context.Background()
	encoded, err := hash.HashPassword("rotated-secret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	if err := provider.SetPasswordHash(ctx, "alice", encoded); err != nil {
		t.Fatalf("SetPasswordHash(update): %v", err)
	}

	if _, _, err := provider.Authenticate(ctx, "alice", "rotated-secret"); err != nil {
		t.Fatalf("Authenticate(rotated): %v", err)
	}

	if _, _, err := provider.Authenticate(ctx, "alice", argonPassword); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("Authenticate(old password) = %v, want ErrInvalidCredentials", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}

	if info.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %o, want 600", info.Mode().Perm())
	}

	data, err := os.ReadFile(path) //nolint:gosec // G304: temp path created by the test.
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	if !strings.Contains(string(data), "# hex/auth/file fixture") {
		t.Errorf("rewrite lost comments:\n%s", data)
	}

	newEncoded, err := hash.HashPassword("new-user-secret")
	if err != nil {
		t.Fatalf("HashPassword(new user): %v", err)
	}

	if err := provider.SetPasswordHash(ctx, "carol", newEncoded); err != nil {
		t.Fatalf("SetPasswordHash(add): %v", err)
	}

	reloaded, err := file.FromPath(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}

	if _, _, err := reloaded.Authenticate(ctx, "carol", "new-user-secret"); err != nil {
		t.Fatalf("Authenticate(carol after reload): %v", err)
	}

	if _, _, err := reloaded.Authenticate(ctx, "bob", bcryptPassword); err != nil {
		t.Fatalf("Authenticate(bob preserved): %v", err)
	}
}

func TestProvider_respectsContextCancellationAndBcryptFixture(t *testing.T) {
	provider, err := file.FromString(string(fixture(t, "users.htpasswd")))
	if err != nil {
		t.Fatalf("FromString: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, _, err := provider.FindByID(ctx, "alice"); !errors.Is(err, context.Canceled) {
		t.Errorf("FindByID(canceled) = %v, want context.Canceled", err)
	}

	if _, _, err := provider.Authenticate(ctx, "alice", argonPassword); !errors.Is(err, context.Canceled) {
		t.Errorf("Authenticate(canceled) = %v, want context.Canceled", err)
	}

	if err := provider.SetPasswordHash(ctx, "alice", "irrelevant"); !errors.Is(err, context.Canceled) {
		t.Errorf("SetPasswordHash(canceled) = %v, want context.Canceled", err)
	}
}

func TestProvider_acceptsGeneratedArgon2idAndBcryptHashes(t *testing.T) {
	argon, err := hash.HashPassword("generated-argon")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	bcryptHash, err := bcrypt.GenerateFromPassword([]byte("generated-bcrypt"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}

	provider, err := file.FromString("argon:" + argon + "\nbcrypt:" + string(bcryptHash) + "\n")
	if err != nil {
		t.Fatalf("FromString: %v", err)
	}

	ctx := context.Background()
	if _, _, err := provider.Authenticate(ctx, "argon", "generated-argon"); err != nil {
		t.Fatalf("argon auth: %v", err)
	}

	if _, _, err := provider.Authenticate(ctx, "bcrypt", "generated-bcrypt"); err != nil {
		t.Fatalf("bcrypt auth: %v", err)
	}
}

var _ fs.FS = testdataFS
