package provider_test

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/crypt"
	cryptprovider "github.com/jordanbrauer/hex/crypt/provider"
	hexerrors "github.com/jordanbrauer/hex/errors"
	hexlog "github.com/jordanbrauer/hex/log"
)

//go:embed testdata
var testdataFS embed.FS

func testConfigs(t *testing.T) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testdataFS, "testdata")
	if err != nil {
		t.Fatalf("fs.Sub(testdata): %v", err)
	}

	return sub
}

func bootstrapWithConfig(t *testing.T, extraSources ...fs.FS) *hex.App {
	t.Helper()

	sources := []fs.FS{cryptprovider.Configs()}
	sources = append(sources, extraSources...)

	kernel := hex.New()

	if err := kernel.Register(
		&configprovider.Provider{Sources: sources},
		&cryptprovider.Provider{},
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	return kernel
}

func makeKeyring(t *testing.T, kernel *hex.App) *crypt.Keyring {
	t.Helper()

	ring, err := container.Make[*crypt.Keyring](kernel, cryptprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("Make(crypt): %v", err)
	}

	return ring
}

func clearKeyEnv(t *testing.T) {
	t.Helper()

	t.Setenv(cryptprovider.EnvAppKey, "")
	t.Setenv(cryptprovider.EnvAppKeyPrevious, "")
}

func generatedKey(t *testing.T, id string) string {
	t.Helper()

	raw, err := crypt.GenerateKey(id)
	if err != nil {
		t.Fatalf("GenerateKey(%q): %v", id, err)
	}

	return raw
}

func keyMaterialPart(t *testing.T, raw string) string {
	t.Helper()

	_, encoded, ok := strings.Cut(raw, ":")
	if !ok {
		t.Fatalf("key %q has no separator", raw)
	}

	return encoded
}

func TestConfigs_exposeEmbeddedCryptDefaults(t *testing.T) {
	configs := cryptprovider.Configs()

	for _, name := range []string{"crypt.toml", "crypt.cue"} {
		data, err := fs.ReadFile(configs, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}

		if len(data) == 0 {
			t.Errorf("%s is empty", name)
		}
	}
}

func TestProvider_registerDoesNotResolveConfigOrTouchContainer(t *testing.T) {
	kernel := hex.New()
	p := &cryptprovider.Provider{}

	// No config provider is registered: if Register resolved config or did any
	// container.Make, this would fail.
	if err := p.Register(kernel); err != nil {
		t.Fatalf("Register without config provider: %v", err)
	}

	if !kernel.Container().Has(cryptprovider.DefaultBinding) {
		t.Fatal(`Register did not bind "crypt"`)
	}

	if _, err := kernel.Make(cryptprovider.DefaultBinding); err == nil {
		t.Fatal("Make(crypt) succeeded before Boot")
	} else if hexerrors.CodeOf(err) != "crypt.not_initialized" {
		t.Errorf("Make before Boot code = %q, want crypt.not_initialized (%v)", hexerrors.CodeOf(err), err)
	}
}

func TestProvider_bootLoadsConfigKeyringAndDecryptsPreviousKeys(t *testing.T) {
	clearKeyEnv(t)

	kernel := bootstrapWithConfig(t, testConfigs(t))
	ring := makeKeyring(t, kernel)

	if got := ring.CurrentKeyID(); got != "v2" {
		t.Errorf("CurrentKeyID = %q, want v2", got)
	}

	gotIDs := ring.KeyIDs()
	if len(gotIDs) != 3 || gotIDs[0] != "v2" || !contains(gotIDs, "v1") || !contains(gotIDs, "v0") {
		t.Errorf("KeyIDs = %v, want current v2 plus previous v1 and v0", gotIDs)
	}

	ciphertext, err := ring.EncryptString("from current", crypt.WithContext("ctx"))
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}

	if !strings.HasPrefix(ciphertext, "hxc1:v2:") {
		t.Errorf("ciphertext = %q, want hxc1:v2 envelope", ciphertext)
	}

	previousKey, err := crypt.ParseKey("v1:IiMkJSYnKCkqKywtLi8wMTIzNDU2Nzg5Ojs8PT4_QEE")
	if err != nil {
		t.Fatalf("ParseKey(previous): %v", err)
	}

	oldRing, err := crypt.NewKeyring(previousKey)
	if err != nil {
		t.Fatalf("NewKeyring(previous): %v", err)
	}

	legacy, err := oldRing.EncryptString("from previous", crypt.WithContext("ctx"))
	if err != nil {
		t.Fatalf("old EncryptString: %v", err)
	}

	plaintext, err := ring.DecryptString(legacy, crypt.WithContext("ctx"))
	if err != nil {
		t.Fatalf("DecryptString(previous): %v", err)
	}

	if plaintext != "from previous" {
		t.Errorf("plaintext = %q, want from previous", plaintext)
	}
}

func TestProvider_envOverridesConfigAndParsesPreviousList(t *testing.T) {
	clearKeyEnv(t)

	current := generatedKey(t, "v4")
	previous1 := generatedKey(t, "v5")
	previous2 := generatedKey(t, "v6")

	t.Setenv(cryptprovider.EnvAppKey, current)
	t.Setenv(cryptprovider.EnvAppKeyPrevious, previous1+", "+previous2)

	kernel := bootstrapWithConfig(t, testConfigs(t))
	ring := makeKeyring(t, kernel)

	if got := ring.CurrentKeyID(); got != "v4" {
		t.Errorf("CurrentKeyID = %q, want env key v4", got)
	}

	gotIDs := ring.KeyIDs()
	if len(gotIDs) != 3 || gotIDs[0] != "v4" {
		t.Fatalf("KeyIDs = %v, want current v4 plus two env previous keys", gotIDs)
	}

	if contains(gotIDs, "v2") || contains(gotIDs, "v1") || contains(gotIDs, "v0") {
		t.Errorf("KeyIDs = %v, config fixture keys should not be present when env is set", gotIDs)
	}

	oldRing, err := crypt.ParseKeyring(previous2)
	if err != nil {
		t.Fatalf("ParseKeyring(previous2): %v", err)
	}

	legacy, err := oldRing.EncryptString("from env previous")
	if err != nil {
		t.Fatalf("old EncryptString: %v", err)
	}

	plaintext, err := ring.DecryptString(legacy)
	if err != nil {
		t.Fatalf("DecryptString(env previous): %v", err)
	}

	if plaintext != "from env previous" {
		t.Errorf("plaintext = %q, want from env previous", plaintext)
	}
}

func TestProvider_sourceWinsOverEnvAndConfigAndWorksWithoutConfigProvider(t *testing.T) {
	clearKeyEnv(t)

	envKey := generatedKey(t, "v9")
	t.Setenv(cryptprovider.EnvAppKey, envKey)

	sourceCurrent := generatedKey(t, "v7")
	sourcePrevious := generatedKey(t, "v8")

	kernel := hex.New()

	if err := kernel.Register(&cryptprovider.Provider{
		Source: cryptprovider.KeySourceFunc(func(context.Context) (string, []string, error) {
			return sourceCurrent, []string{sourcePrevious}, nil
		}),
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	ring := makeKeyring(t, kernel)

	if got := ring.CurrentKeyID(); got != "v7" {
		t.Errorf("CurrentKeyID = %q, want source key v7", got)
	}

	if contains(ring.KeyIDs(), "v9") {
		t.Errorf("KeyIDs = %v, env key should not win over explicit Source", ring.KeyIDs())
	}

	oldRing, err := crypt.ParseKeyring(sourcePrevious)
	if err != nil {
		t.Fatalf("ParseKeyring(sourcePrevious): %v", err)
	}

	legacy, err := oldRing.EncryptString("from source previous")
	if err != nil {
		t.Fatalf("old EncryptString: %v", err)
	}

	if _, err := ring.DecryptString(legacy); err != nil {
		t.Fatalf("DecryptString(source previous): %v", err)
	}
}

func TestProvider_sourceErrorIsCanonicalAndDoesNotLeakMaterial(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(&cryptprovider.Provider{
		Source: cryptprovider.KeySourceFunc(func(context.Context) (string, []string, error) {
			return "", nil, errors.New("vault failed for key v1:super-secret-material")
		}),
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err := kernel.Bootstrap(context.Background())
	if err == nil {
		t.Fatal("Bootstrap succeeded; want source error")
	}

	if code := hexerrors.CodeOf(err); code != "crypt.key_source" {
		t.Errorf("code = %q, want crypt.key_source (%v)", code, err)
	}

	if strings.Contains(err.Error(), "super-secret-material") {
		t.Errorf("error leaked source material: %v", err)
	}
}

func TestProvider_bootFailsWithoutConfigProvider(t *testing.T) {
	clearKeyEnv(t)

	kernel := hex.New()

	if err := kernel.Register(&cryptprovider.Provider{}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err := kernel.Bootstrap(context.Background())
	if err == nil {
		t.Fatal("Bootstrap succeeded without config provider")
	}

	if !strings.Contains(err.Error(), "resolve config") {
		t.Errorf("error = %v, want config resolution context", err)
	}
}

func TestProvider_missingKeyFailsClearly(t *testing.T) {
	clearKeyEnv(t)

	kernel := hex.New()

	if err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{cryptprovider.Configs()}},
		&cryptprovider.Provider{},
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err := kernel.Bootstrap(context.Background())
	if err == nil {
		t.Fatal("Bootstrap succeeded without a key")
	}

	if !errors.Is(err, crypt.ErrMissingKey) {
		t.Errorf("error = %v, want ErrMissingKey", err)
	}

	if code := hexerrors.CodeOf(err); code != "crypt.missing_key" {
		t.Errorf("code = %q, want crypt.missing_key", code)
	}
}

// TestProvider_allowMissingKeyBootsAndDefersFailure proves an app can boot
// before its first key is generated (so `myapp key generate` works), while
// resolving the keyring still fails with crypt.ErrMissingKey.
func TestProvider_allowMissingKeyBootsAndDefersFailure(t *testing.T) {
	clearKeyEnv(t)

	kernel := hex.New()

	if err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{cryptprovider.Configs()}},
		&cryptprovider.Provider{AllowMissingKey: true},
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap with AllowMissingKey: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	if _, err := container.Make[*crypt.Keyring](kernel, cryptprovider.DefaultBinding); !errors.Is(err, crypt.ErrMissingKey) {
		t.Fatalf("Make(crypt) error = %v, want crypt.ErrMissingKey", err)
	}
}

func TestProvider_invalidKeyFailsClearlyWithoutLeaking(t *testing.T) {
	clearKeyEnv(t)
	t.Setenv(cryptprovider.EnvAppKey, "v1:not-base64-secret")

	kernel := hex.New()

	if err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{cryptprovider.Configs()}},
		&cryptprovider.Provider{},
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err := kernel.Bootstrap(context.Background())
	if err == nil {
		t.Fatal("Bootstrap succeeded with invalid key")
	}

	if !errors.Is(err, crypt.ErrInvalidKey) {
		t.Errorf("error = %v, want ErrInvalidKey", err)
	}

	if code := hexerrors.CodeOf(err); code != "crypt.invalid_key" {
		t.Errorf("code = %q, want crypt.invalid_key", code)
	}

	if strings.Contains(err.Error(), "not-base64-secret") {
		t.Errorf("error leaked configured key: %v", err)
	}
}

func TestProvider_duplicateKeyIDFails(t *testing.T) {
	clearKeyEnv(t)

	current := generatedKey(t, "v1")

	kernel := hex.New()

	if err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{cryptprovider.Configs()}},
		&cryptprovider.Provider{
			Source: cryptprovider.KeySourceFunc(func(context.Context) (string, []string, error) {
				return current, []string{current}, nil
			}),
		},
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err := kernel.Bootstrap(context.Background())
	if !errors.Is(err, crypt.ErrInvalidKey) {
		t.Errorf("error = %v, want ErrInvalidKey for duplicate id", err)
	}
}

func TestProvider_shutdownReleasesKeyringBinding(t *testing.T) {
	clearKeyEnv(t)

	kernel := hex.New()
	p := &cryptprovider.Provider{}

	if err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{cryptprovider.Configs(), testConfigs(t)}},
		p,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	if err := kernel.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	if err := p.Shutdown(context.Background(), kernel); err != nil {
		t.Fatalf("second Shutdown: %v", err)
	}

	if _, err := kernel.Make(cryptprovider.DefaultBinding); err == nil {
		t.Fatal("Make(crypt) succeeded after Shutdown")
	} else if hexerrors.CodeOf(err) != "crypt.not_initialized" {
		t.Errorf("post-shutdown code = %q, want crypt.not_initialized", hexerrors.CodeOf(err))
	}
}

type redactionSource struct {
	Secret string
}

func (s redactionSource) LoadKeys(context.Context) (string, []string, error) {
	return "", nil, nil
}

func TestProvider_diagnosticsAndLogsRedactKeyMaterial(t *testing.T) {
	clearKeyEnv(t)

	configs := testConfigs(t)
	configData, err := fs.ReadFile(configs, "crypt.toml")
	if err != nil {
		t.Fatalf("read crypt fixture: %v", err)
	}

	current := "v2:ERITFBUWFxgZGhscHR4fICEiIyQlJicoKSorLC0uLzA"
	previous := "v1:IiMkJSYnKCkqKywtLi8wMTIzNDU2Nzg5Ojs8PT4_QEE"

	if !bytes.Contains(configData, []byte(current)) {
		t.Fatalf("crypt fixture does not contain the expected current key:\n%s", configData)
	}

	var logs bytes.Buffer

	hexlog.Init(hexlog.WithLevel(hexlog.InfoLevel), hexlog.WithoutStyles())
	hexlog.SetOutput(&logs)
	t.Cleanup(func() {
		hexlog.Init()
	})

	p := &cryptprovider.Provider{}
	kernel := hex.New()

	if err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{cryptprovider.Configs(), configs}},
		p,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	secrets := []string{current, previous, keyMaterialPart(t, current), keyMaterialPart(t, previous)}

	for _, rendered := range providerRepresentations(p) {
		assertNoSecrets(t, "provider diagnostics", rendered, secrets...)
	}

	logOutput := logs.String()

	if !strings.Contains(logOutput, "crypt/provider: ready") {
		t.Errorf("expected readiness log, got %q", logOutput)
	}

	if !strings.Contains(logOutput, "key_id=v2") {
		t.Errorf("expected key id in log, got %q", logOutput)
	}

	assertNoSecrets(t, "provider logs", logOutput, secrets...)
}

func TestProvider_sourceConfigRedactedFromFormattingAndJSON(t *testing.T) {
	sourceProvider := cryptprovider.Provider{Source: redactionSource{Secret: "source-secret-value"}}

	for _, rendered := range providerRepresentations(&sourceProvider) {
		assertNoSecrets(t, "provider formatting", rendered, "source-secret-value")
	}

	for name, value := range map[string]any{
		"pointer": &sourceProvider,
		"value":   sourceProvider,
	} {
		t.Run("json redacts "+name, func(t *testing.T) {
			providerJSON, err := json.Marshal(value)
			if err != nil {
				t.Fatalf("json.Marshal(provider): %v", err)
			}

			assertNoSecrets(t, "provider JSON", string(providerJSON), "source-secret-value")

			if !strings.Contains(string(providerJSON), `"binding":"crypt"`) {
				t.Errorf("provider JSON = %s, want binding", providerJSON)
			}
		})
	}
}

func providerRepresentations(p *cryptprovider.Provider) []string {
	return []string{
		p.String(),
		p.GoString(),
		fmt.Sprintf("%v", p),
		fmt.Sprintf("%+v", p),
		fmt.Sprintf("%#v", p),
		fmt.Sprintf("%s", p),
		fmt.Sprintf("%q", p),
		fmt.Sprintf("%d", p),
		fmt.Sprintf("%f", p),
		fmt.Sprintf("%8v", p),
		fmt.Sprintf("%v", *p),
		fmt.Sprintf("%+v", *p),
		fmt.Sprintf("%#v", *p),
		fmt.Sprintf("%s", *p),
		fmt.Sprintf("%q", *p),
		fmt.Sprintf("%d", *p),
		fmt.Sprintf("%f", *p),
		fmt.Sprintf("%8v", *p),
	}
}

func assertNoSecrets(t *testing.T, label, rendered string, secrets ...string) {
	t.Helper()

	for _, secret := range secrets {
		if strings.Contains(rendered, secret) {
			t.Errorf("%s leaked %q: %s", label, secret, rendered)
		}
	}
}

func TestArchitecture_cryptProviderAvoidsTransportAndDomainDependencies(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg struct {
		ImportPath string
		Imports    []string
	}

	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	forbidden := []string{
		"github.com/jordanbrauer/hex/web",
		"github.com/jordanbrauer/hex/model",
		"github.com/jordanbrauer/hex/auth",
		"github.com/jordanbrauer/hex/session",
		"github.com/jordanbrauer/hex/lua",
		"github.com/jordanbrauer/hex/mcp",
		"github.com/jordanbrauer/hex/tui",
		"github.com/jordanbrauer/hex/cmd",
	}

	for _, imp := range pkg.Imports {
		for _, prefix := range forbidden {
			if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
				t.Errorf("crypt/provider imports forbidden package %q", imp)
			}
		}
	}
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}

	return false
}
