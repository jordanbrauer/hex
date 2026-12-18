package provider_test

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/crypt"
	cryptprovider "github.com/jordanbrauer/hex/crypt/provider"
	hexerrors "github.com/jordanbrauer/hex/errors"
)

func runCobra(t *testing.T, cmd *cobra.Command, args ...string) (string, string, error) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs(args)

	err := cmd.Execute()

	return stdout.String(), stderr.String(), err
}

func parseGeneratedOutput(t *testing.T, output string) string {
	t.Helper()

	key := strings.TrimSpace(output)
	if key == "" {
		t.Fatal("command printed no key")
	}

	if strings.Contains(key, "\n") {
		t.Fatalf("command printed multiple lines:\n%s", output)
	}

	parsed, err := crypt.ParseKey(key)
	if err != nil {
		t.Fatalf("printed key did not parse: %v", err)
	}

	if parsed.ID() != crypt.DefaultKeyID {
		t.Errorf("printed key id = %q, want %q", parsed.ID(), crypt.DefaultKeyID)
	}

	_, encoded, _ := strings.Cut(key, ":")

	material, err := decodeKeyMaterial(encoded)
	if err != nil {
		t.Fatalf("decode printed key: %v", err)
	}

	if len(material) != crypt.KeySize {
		t.Errorf("printed key material = %d bytes, want %d", len(material), crypt.KeySize)
	}

	return key
}

func decodeKeyMaterial(encoded string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(encoded)
}

func TestKeyGenerate_printsFresh32ByteBase64URLKeys(t *testing.T) {
	firstOut, firstErr, err := runCobra(t, cryptprovider.KeyGenerateCommand())
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	if firstErr != "" {
		t.Errorf("stderr = %q, want empty", firstErr)
	}

	first := parseGeneratedOutput(t, firstOut)

	secondOut, _, err := runCobra(t, cryptprovider.KeyGenerateCommand())
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}

	second := parseGeneratedOutput(t, secondOut)

	if first == second {
		t.Fatal("two generate runs returned the same key")
	}
}

func TestKeyCommand_mountsKeyGenerateSubcommand(t *testing.T) {
	cmd := cryptprovider.KeyCommand()

	if cmd.Use != "key" {
		t.Errorf("Use = %q, want key", cmd.Use)
	}

	found := false

	for _, sub := range cmd.Commands() {
		if sub.Use == "generate" {
			found = true
		}
	}

	if !found {
		t.Fatal("key command has no generate subcommand")
	}

	out, _, err := runCobra(t, cryptprovider.KeyCommand(), "generate")
	if err != nil {
		t.Fatalf("key generate: %v", err)
	}

	parseGeneratedOutput(t, out)
}

func TestKeyGenerate_writeCreatesSecureEnvFileAtomically(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, ".env")

	out, _, err := runCobra(t, cryptprovider.KeyGenerateCommand(), "--write", target)
	if err != nil {
		t.Fatalf("key generate --write: %v", err)
	}

	if strings.Contains(out, "HEX_APP_KEY=v1:") {
		t.Errorf("write output leaked the key: %q", out)
	}

	if !strings.Contains(out, "wrote HEX_APP_KEY to "+target) {
		t.Errorf("write output = %q, want confirmation with path", out)
	}

	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat written file: %v", err)
	}

	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("file mode = %o, want 600", perm)
	}

	data, err := os.ReadFile(target) //nolint:gosec // G304: path is created by this test
	if err != nil {
		t.Fatalf("read written file: %v", err)
	}

	value, ok := strings.CutPrefix(string(data), "HEX_APP_KEY=")
	if !ok {
		t.Fatalf("written file = %q, want HEX_APP_KEY=... line", data)
	}

	raw := strings.TrimSuffix(value, "\n")
	parseGeneratedOutput(t, raw)

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}

	if len(entries) != 1 || entries[0].Name() != ".env" {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}

		t.Errorf("directory entries = %v, want only .env (no backups or temp files)", names)
	}
}

func TestKeyGenerate_writeRefusesSilentOverwriteWithoutBackup(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, ".env")
	original := "EXISTING=1\n"

	if err := os.WriteFile(target, []byte(original), 0o600); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	out, _, err := runCobra(t, cryptprovider.KeyGenerateCommand(), "--write", target)
	if err == nil {
		t.Fatal("write over existing file succeeded; want refusal")
	}

	if !strings.Contains(err.Error(), "already exists") || !strings.Contains(err.Error(), "--force") {
		t.Errorf("overwrite error = %v, want already exists + --force guidance", err)
	}

	if strings.Contains(out, "HEX_APP_KEY") {
		t.Errorf("refused write printed a key: %q", out)
	}

	data, err := os.ReadFile(target) //nolint:gosec // G304: path is created by this test
	if err != nil {
		t.Fatalf("read unchanged file: %v", err)
	}

	if string(data) != original {
		t.Errorf("existing file changed to %q, want %q", data, original)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}

	if len(entries) != 1 {
		t.Errorf("refused write left extra files: %v", entries)
	}

	if err := os.Chmod(target, 0o644); err != nil { //nolint:gosec // G302: intentionally seed a looser mode to prove --force tightens to 0600
		t.Fatalf("chmod: %v", err)
	}

	if _, _, err := runCobra(t, cryptprovider.KeyGenerateCommand(), "--write", target, "--force"); err != nil {
		t.Fatalf("key generate --write --force: %v", err)
	}

	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat forced file: %v", err)
	}

	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("forced file mode = %o, want 600", perm)
	}

	data, err = os.ReadFile(target) //nolint:gosec // G304: path is created by this test
	if err != nil {
		t.Fatalf("read forced file: %v", err)
	}

	if !strings.HasPrefix(string(data), "HEX_APP_KEY=v1:") {
		t.Errorf("forced file = %q, want HEX_APP_KEY=v1:... line", data)
	}

	entries, err = os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}

	if len(entries) != 1 || entries[0].Name() != ".env" {
		t.Errorf("forced write left extra files (backup?): %v", entries)
	}
}

func TestKeyGenerate_forceRequiresWrite(t *testing.T) {
	_, _, err := runCobra(t, cryptprovider.KeyGenerateCommand(), "--force")
	if err == nil {
		t.Fatal("--force without --write succeeded")
	}

	if code := hexerrors.CodeOf(err); code != "key.invalid_flags" {
		t.Errorf("code = %q, want key.invalid_flags", code)
	}
}

func TestKeyGenerate_rejectsPositionalArgumentWithoutEcho(t *testing.T) {
	secret := "do-not-echo-this-secret"
	out, errOut, err := runCobra(t, cryptprovider.KeyGenerateCommand(), secret)
	if err == nil {
		t.Fatal("positional argument succeeded")
	}

	if code := hexerrors.CodeOf(err); code != "key.unexpected_argument" {
		t.Errorf("code = %q, want key.unexpected_argument", code)
	}

	for _, rendered := range []string{err.Error(), out, errOut} {
		if strings.Contains(rendered, secret) {
			t.Errorf("command echoed rejected secret argument: %q", rendered)
		}
	}
}

func TestKeyGenerate_exposesOnlySafeFlags(t *testing.T) {
	cmd := cryptprovider.KeyGenerateCommand()

	for _, name := range []string{"key", "secret", "password", "passphrase", "token"} {
		if cmd.Flags().Lookup(name) != nil {
			t.Errorf("key generate exposes secret-like flag --%s", name)
		}
	}

	if cmd.Flags().Lookup("write") == nil {
		t.Error("key generate missing --write flag")
	}

	if cmd.Flags().Lookup("force") == nil {
		t.Error("key generate missing --force flag")
	}
}

func TestKeyGenerate_writeFailsCleanlyWhenDirectoryMissing(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "missing", ".env")

	_, _, err := runCobra(t, cryptprovider.KeyGenerateCommand(), "--write", target)
	if err == nil {
		t.Fatal("write into missing directory succeeded")
	}

	if _, statErr := os.Stat(target); !os.IsNotExist(statErr) {
		t.Errorf("target exists after failed write: %v", statErr)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}

	if len(entries) != 0 {
		t.Errorf("failed write left files behind: %v", entries)
	}
}
