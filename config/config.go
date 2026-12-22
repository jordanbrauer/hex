// Package config loads application configuration from embedded TOML files,
// user override files, and environment variables.
//
// Each TOML file is a namespace. A file named "database.toml" creates a
// namespace called "database"; its keys are addressed as
// `config.String("database.<key.path>")`. This mirrors the pattern used in
// production by real Go services.
//
// A path may carry a source prefix — `config.String("hex:database.dsn")` —
// to read the raw TOML contributed by one named source layer instead of the
// merged effective value. See Config.Sources and Source.
//
// Priority order for each namespace (highest wins):
//
//  1. environment variables (mapped via env.yaml)
//  2. user config files with the same filename
//  3. embedded default TOML files
//
// The env.yaml file is a binding declaration, not app config. See ADR-0005.
// Its top-level keys are namespaces; its leaves map dotted config keys to
// environment variable names:
//
//	database:
//	  dsn: MYAPP_DATABASE_DSN
//	log:
//	  level: MYAPP_LOG_LEVEL
//
// Example:
//
//	//go:embed defaults/*.toml env.yaml
//	var configFS embed.FS
//
//	store, err := config.Load(config.Config{
//	    Defaults:    configFS,
//	    DefaultsDir: "defaults",
//	    EnvMap:      configFS,
//	    EnvMapFile:  "env.yaml",
//	    UserDir:     "~/.config/myapp",
//	})
//	if err != nil { return err }
//
//	dsn := store.String("database.dsn")
//	port := store.Int("server.port")
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"cuelang.org/go/cue"
	"github.com/joho/godotenv"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

// Config configures a Load call.
type Config struct {
	// Sources is an ordered list of fs.FS layers. Each source is scanned
	// for *.toml + *.cue files; later sources override earlier ones for
	// the same namespace (for TOML) or unify with them (for CUE).
	//
	// Wrap a layer in Source to give it a name for source-prefixed reads
	// without changing the []fs.FS shape. Named and unnamed layers share
	// the same ordering; unnamed layers contribute only to the merged view.
	//
	// Typical ordering:
	//
	//	[]fs.FS{
	//	    config.Source{Name: "hex", FS: hexdb.Configs()},
	//	    config.Source{Name: "app", FS: appconfig.Files},
	//	}
	Sources []fs.FS

	// SourcesDir is the subdirectory scanned within each source. Empty
	// means the source's root.
	SourcesDir string

	// UserDir is an optional directory on disk containing user override
	// files. For each namespace <name>, if UserDir contains a matching
	// <name>.toml it is merged over the layered sources. Leading ~ in
	// UserDir is expanded to the user's home directory. Missing UserDir
	// is not an error.
	UserDir string

	// EnvMap is an fs.FS containing the env-var binding YAML. Optional.
	EnvMap fs.FS

	// EnvMapFile is the path within EnvMap to the binding YAML. When empty,
	// no env-var bindings are applied.
	EnvMapFile string

	// EnvFile is an optional path to a .env file loaded before env-var
	// bindings resolve. Missing files are ignored.
	//
	// When Environment is non-empty, Load also attempts to load
	// `<EnvFile>.<Environment>` FIRST (so values there win over the
	// base .env). Common pattern:
	//
	//	.env               local defaults (typically gitignored)
	//	.env.test          committed; test overrides
	//	.env.production    committed; production overrides
	//
	// OS env still wins over anything godotenv loads.
	EnvFile string

	// Environment names the runtime environment. When non-empty, Load
	// also loads `<EnvFile>.<Environment>` (see EnvFile above) to
	// apply env-specific overrides.
	//
	// Env-bound values (declared in EnvMap / env.yaml) participate in
	// CUE schema validation at Load time, so bad env overrides fail
	// loudly like bad TOML values would.
	Environment string

	// StrictValidation, when true, causes Load to return an error if any
	// loaded TOML namespace has no matching schema. Off by default —
	// consumers opt into schemas per-namespace.
	StrictValidation bool
}

// Source is a named config layer. It implements fs.FS by delegating to FS,
// so it can be placed directly in Config.Sources alongside unnamed fs.FS
// layers and participates in the same ordered merge.
//
// Name is convention-only: "hex" for framework providers, "app" for the
// consumer's config directory, or a vendor label such as "stripe". An empty
// Name keeps the layer unnamed (merged view only, not addressable by a
// source prefix).
type Source struct {
	Name string
	FS   fs.FS
}

// Open opens name in the underlying FS.
func (s Source) Open(name string) (fs.File, error) {
	fsys, err := s.underlying()
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}

	return fsys.Open(name)
}

// ReadDir reads directory name in the underlying FS.
func (s Source) ReadDir(name string) ([]fs.DirEntry, error) {
	fsys, err := s.underlying()
	if err != nil {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: err}
	}

	return fs.ReadDir(fsys, name)
}

// ReadFile reads file name in the underlying FS.
func (s Source) ReadFile(name string) ([]byte, error) {
	fsys, err := s.underlying()
	if err != nil {
		return nil, &fs.PathError{Op: "read", Path: name, Err: err}
	}

	return fs.ReadFile(fsys, name)
}

// Stat stats name in the underlying FS.
func (s Source) Stat(name string) (fs.FileInfo, error) {
	fsys, err := s.underlying()
	if err != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: err}
	}

	return fs.Stat(fsys, name)
}

func (s Source) underlying() (fs.FS, error) {
	if s.FS == nil {
		return nil, fs.ErrInvalid
	}

	return s.FS, nil
}

// Store holds all loaded configuration namespaces. Each namespace is a
// separate *viper.Viper with its own defaults, overrides, and env-var
// bindings. Value access uses dotted paths of the form
// "<namespace>.<key.path>", optionally prefixed with "<source>:" to read a
// single named Source layer's raw TOML.
type Store struct {
	namespaces map[string]*viper.Viper
	sources    map[string]map[string]*viper.Viper
	schemas    *schemaSet
}

// Load builds a Store by walking every cfg.Sources FS in order, merging
// any user override files from cfg.UserDir, and binding env-var
// overrides. CUE schemas found in any source are unified per
// namespace and applied at the end. Missing files (empty source, no
// user dir, no .env) are not errors.
func Load(cfg Config) (*Store, error) {
	if err := applyEnvFiles(cfg); err != nil {
		return nil, err
	}

	envBindings, err := loadEnvMap(cfg)
	if err != nil {
		return nil, err
	}

	userDir, err := expandHome(cfg.UserDir)
	if err != nil {
		return nil, fmt.Errorf("config: expand user dir: %w", err)
	}

	found, err := discoverNamespaces(cfg)
	if err != nil {
		return nil, err
	}

	s := &Store{
		namespaces: make(map[string]*viper.Viper, len(found.order)),
		sources:    make(map[string]map[string]*viper.Viper, len(found.sourceNames)),
	}

	for _, name := range found.sourceNames {
		s.sources[name] = make(map[string]*viper.Viper)
	}

	for _, name := range found.order {
		layers := found.files[name]

		v, err := loadNamespaceLayers(layers, userDir, envBindings[name])
		if err != nil {
			return nil, fmt.Errorf("config: load %s: %w", name, err)
		}

		s.namespaces[name] = v

		bySource := make(map[string][]namespaceSource)
		for _, layer := range layers {
			if layer.sourceName != "" {
				bySource[layer.sourceName] = append(bySource[layer.sourceName], layer)
			}
		}

		for _, sourceName := range found.sourceNames {
			srcLayers := bySource[sourceName]
			if len(srcLayers) == 0 {
				continue
			}

			sv, err := loadLayerTOML(srcLayers)
			if err != nil {
				return nil, fmt.Errorf("config: load %s from source %q: %w", name, sourceName, err)
			}

			s.sources[sourceName][name] = sv
		}
	}

	if err := s.attachSchemas(cfg); err != nil {
		return nil, err
	}

	return s, nil
}

// applyEnvFiles loads the env-specific overlay before the base .env.
// godotenv does not overwrite values already set, so this yields the desired
// precedence: OS env > .env.<env> > .env.
func applyEnvFiles(cfg Config) error {
	if cfg.EnvFile == "" {
		return nil
	}

	if cfg.Environment != "" {
		if err := loadEnvFile(cfg.EnvFile + "." + cfg.Environment); err != nil {
			return err
		}
	}

	return loadEnvFile(cfg.EnvFile)
}

// namespaceSources collects the TOML files that contribute to each namespace.
// order preserves first-seen order across sources so iteration is
// deterministic even though the map is not.
type namespaceSources struct {
	order       []string
	files       map[string][]namespaceSource
	sourceNames []string
}

// discoverNamespaces walks every configured source in order and records the
// .toml files each namespace draws from. A missing source directory is not an
// error.
func discoverNamespaces(cfg Config) (*namespaceSources, error) {
	sourcesDir := cfg.SourcesDir
	if sourcesDir == "" {
		sourcesDir = "."
	}

	found := &namespaceSources{files: map[string][]namespaceSource{}}
	seenSource := make(map[string]bool)

	for srcIdx, src := range cfg.Sources {
		if src == nil {
			continue
		}

		srcName, srcFS, err := unwrapSource(src, srcIdx)
		if err != nil {
			return nil, err
		}

		if srcFS == nil {
			continue
		}

		recordSourceName(found, seenSource, srcName)

		entries, err := fs.ReadDir(srcFS, sourcesDir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}

			return nil, fmt.Errorf("config: read source[%d]: %w", srcIdx, err)
		}

		recordNamespaceFiles(found, entries, srcFS, sourcesDir, srcName)
	}

	return found, nil
}

func recordSourceName(found *namespaceSources, seen map[string]bool, name string) {
	if name == "" || seen[name] {
		return
	}

	seen[name] = true
	found.sourceNames = append(found.sourceNames, name)
}

func recordNamespaceFiles(found *namespaceSources, entries []fs.DirEntry, srcFS fs.FS, dir, sourceName string) {
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".toml" {
			continue
		}

		name := strings.TrimSuffix(entry.Name(), ".toml")
		if _, seen := found.files[name]; !seen {
			found.order = append(found.order, name)
		}

		found.files[name] = append(found.files[name], namespaceSource{
			source:     srcFS,
			dir:        dir,
			filename:   entry.Name(),
			sourceName: sourceName,
		})
	}
}

// namespaceSource describes one contributor to a namespace's values.
type namespaceSource struct {
	source     fs.FS
	dir        string
	filename   string
	sourceName string
}

// attachSchemas gathers CUE schemas from every configured source and
// validates each namespace against the unified schema. Runs after all
// TOML + env merging so validation sees the effective values.
func (s *Store) attachSchemas(cfg Config) error {
	dir := cfg.SourcesDir
	if dir == "" {
		dir = "."
	}

	tomlNS := make(map[string]bool, len(s.namespaces))
	for ns := range s.namespaces {
		tomlNS[ns] = true
	}

	set, err := loadSchemasFromSources(cfg.Sources, dir, tomlNS)
	if err != nil {
		return err
	}

	s.schemas = set

	for ns, v := range s.namespaces {
		if !set.hasSchema(ns) {
			if cfg.StrictValidation {
				return fmt.Errorf("config: strict validation: no schema for namespace %q", ns)
			}

			continue
		}

		values := v.AllSettings()
		if err := set.validate(ns, values); err != nil {
			return err
		}
	}

	return nil
}

// loadLayerTOML reads and merges only the TOML layers in order (first is
// lowest priority, last wins), with no user overrides or env bindings.
func loadLayerTOML(layers []namespaceSource) (*viper.Viper, error) {
	v := viper.New()
	v.SetConfigType("toml")

	for i, layer := range layers {
		data, err := fs.ReadFile(layer.source, path.Join(layer.dir, layer.filename))
		if err != nil {
			return nil, fmt.Errorf("read layer[%d]: %w", i, err)
		}

		if i == 0 {
			if err := v.ReadConfig(bytes.NewReader(data)); err != nil {
				return nil, fmt.Errorf("parse layer[%d]: %w", i, err)
			}
		} else {
			if err := v.MergeConfig(bytes.NewReader(data)); err != nil {
				return nil, fmt.Errorf("merge layer[%d]: %w", i, err)
			}
		}
	}

	return v, nil
}

// loadNamespaceLayers loads all sources contributing to a namespace in
// order (first is lowest priority, last wins), then merges an optional
// UserDir override, then installs env-var bindings.
func loadNamespaceLayers(layers []namespaceSource, userDir string, bindings map[string]string) (*viper.Viper, error) {
	v, err := loadLayerTOML(layers)
	if err != nil {
		return nil, err
	}

	if userDir != "" && len(layers) > 0 {
		userPath := filepath.Join(userDir, layers[0].filename)

		userData, err := os.ReadFile(userPath) //nolint:gosec // G304: path is the caller-provided user overlay file (os.UserConfigDir by default)
		switch {
		case err == nil:
			if err := v.MergeConfig(bytes.NewReader(userData)); err != nil {
				return nil, fmt.Errorf("merge user file %s: %w", userPath, err)
			}
		case errors.Is(err, fs.ErrNotExist):
			// no override: fine
		default:
			return nil, fmt.Errorf("read user file %s: %w", userPath, err)
		}
	}

	for key, envVar := range bindings {
		if err := v.BindEnv(key, envVar); err != nil {
			return nil, fmt.Errorf("bind %s -> %s: %w", key, envVar, err)
		}
	}

	return v, nil
}

// loadEnvMap parses cfg.EnvMap/cfg.EnvMapFile and returns a nested map of
// namespace -> dotted config key -> env var name.
func loadEnvMap(cfg Config) (map[string]map[string]string, error) {
	if cfg.EnvMapFile == "" {
		return nil, nil
	}

	data, err := fs.ReadFile(cfg.EnvMap, cfg.EnvMapFile)
	if err != nil {
		return nil, fmt.Errorf("config: read env map %s: %w", cfg.EnvMapFile, err)
	}

	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("config: parse env map %s: %w", cfg.EnvMapFile, err)
	}

	out := make(map[string]map[string]string)
	for namespace, val := range raw {
		flat := make(map[string]string)
		flattenEnvMap("", val, flat)

		if len(flat) > 0 {
			out[namespace] = flat
		}
	}

	return out, nil
}

// flattenEnvMap turns a nested YAML branch into dotted keys mapped to env-var
// names. Non-string leaves are ignored — env-var names must be strings.
func flattenEnvMap(prefix string, node any, out map[string]string) {
	switch n := node.(type) {
	case map[string]any:
		for k, v := range n {
			next := k
			if prefix != "" {
				next = prefix + "." + k
			}

			flattenEnvMap(next, v, out)
		}
	case string:
		if prefix != "" {
			out[prefix] = n
		}
	}
}

// loadEnvFile applies a .env file if present. Missing files are ignored;
// malformed files return an error. OS env wins over .env.
func loadEnvFile(pathTo string) error {
	err := godotenv.Load(pathTo)
	if err == nil {
		return nil
	}

	var pathErr *os.PathError

	if errors.As(err, &pathErr) && errors.Is(pathErr.Err, fs.ErrNotExist) {
		return nil
	}

	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return fmt.Errorf("config: load env file %s: %w", pathTo, err)
}

// expandHome expands a leading ~ in p to the user's home directory. Empty p
// returns empty; p without a leading ~ is returned unchanged.
func expandHome(p string) (string, error) {
	if p == "" {
		return "", nil
	}

	if !strings.HasPrefix(p, "~/") && p != "~" {
		return p, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	if p == "~" {
		return home, nil
	}

	return filepath.Join(home, p[2:]), nil
}

// unwrapSource extracts a named Source layer's name and underlying FS.
// Unnamed fs.FS layers and Source values with an empty Name return an empty
// name; nil *Source values return a nil FS.
func unwrapSource(src fs.FS, idx int) (string, fs.FS, error) {
	switch s := src.(type) {
	case Source:
		return unwrapNamedSource(s.Name, s.FS, idx)
	case *Source:
		if s == nil {
			return "", nil, nil
		}

		return unwrapNamedSource(s.Name, s.FS, idx)
	default:
		return "", src, nil
	}
}

func unwrapNamedSource(name string, fsys fs.FS, idx int) (string, fs.FS, error) {
	if name == "" {
		if fsys == nil {
			return "", nil, fmt.Errorf("config: source[%d]: nil FS", idx)
		}

		return "", fsys, nil
	}

	if !validSourceName(name) {
		return "", nil, fmt.Errorf("config: source[%d]: invalid source name %q", idx, name)
	}

	if fsys == nil {
		return "", nil, fmt.Errorf("config: source[%d]: nil FS", idx)
	}

	return name, fsys, nil
}

func validSourceName(name string) bool {
	if name == "" {
		return false
	}

	for _, r := range name {
		if r == ':' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}

	return true
}

// splitSourcePrefix splits a lookup path on its first colon into source name
// and remaining path. A path without a colon is unprefixed.
func splitSourcePrefix(fullpath string) (string, string, bool, error) {
	idx := strings.IndexByte(fullpath, ':')
	if idx < 0 {
		return "", fullpath, false, nil
	}

	if idx == 0 {
		return "", "", true, fmt.Errorf("config: validation: path %q: empty source prefix", fullpath)
	}

	name := fullpath[:idx]
	rest := fullpath[idx+1:]

	if !validSourceName(name) {
		return "", "", true, fmt.Errorf("config: validation: path %q: malformed source prefix %q", fullpath, name)
	}

	if rest == "" {
		return "", "", true, fmt.Errorf("config: validation: path %q: missing path after source prefix %q", fullpath, name)
	}

	if strings.HasPrefix(rest, ":") {
		return "", "", true, fmt.Errorf("config: validation: path %q: malformed source prefix %q", fullpath, name+":")
	}

	return name, rest, true, nil
}

// resolve routes fullpath to a Viper view and its remaining key. Prefixed
// paths route to the named source view; unprefixed paths route to the merged
// namespace view. allowBare permits a namespace-only path for Unmarshal.
func (s *Store) resolve(fullpath string, allowBare bool) (*viper.Viper, string, error) {
	sourceName, rest, prefixed, err := splitSourcePrefix(fullpath)
	if err != nil {
		return nil, "", err
	}

	views := s.namespaces
	if prefixed {
		var ok bool

		views, ok = s.sources[sourceName]
		if !ok {
			return nil, "", fmt.Errorf("config: validation: path %q: unknown source prefix %q", fullpath, sourceName)
		}
	}

	if allowBare && !strings.Contains(rest, ".") {
		v, ok := views[rest]
		if !ok {
			return nil, "", unknownNamespaceError(rest, prefixed, sourceName)
		}

		return v, "", nil
	}

	segments := strings.SplitN(rest, ".", 2)
	if len(segments) < 2 {
		return nil, "", fmt.Errorf("config: path %q missing namespace (expected \"<namespace>.<key>\")", fullpath)
	}

	v, ok := views[segments[0]]
	if !ok {
		return nil, "", unknownNamespaceError(segments[0], prefixed, sourceName)
	}

	return v, segments[1], nil
}

func unknownNamespaceError(namespace string, prefixed bool, sourceName string) error {
	if prefixed {
		return fmt.Errorf("config: unknown namespace %q in source %q", namespace, sourceName)
	}

	return fmt.Errorf("config: unknown namespace %q", namespace)
}

// Namespaces returns the sorted list of loaded namespace names. Useful for
// diagnostics and for consumers wiring commands like `myapp config list`.
func (s *Store) Namespaces() []string {
	out := make([]string, 0, len(s.namespaces))
	for k := range s.namespaces {
		out = append(out, k)
	}

	// sort in place; small n, this is fine
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j-1] > out[j]; j-- {
			out[j-1], out[j] = out[j], out[j-1]
		}
	}

	return out
}

// Has reports whether path resolves to a set value.
func (s *Store) Has(fullpath string) bool {
	v, key, err := s.resolve(fullpath, false)
	if err != nil {
		return false
	}

	return v.IsSet(key)
}

// Lookup returns the value at path and surfaces path validation errors.
// A source-prefixed path reads the raw TOML from that named Source layer;
// an unprefixed path reads the merged effective value. Missing keys return
// (nil, nil); an unknown or malformed source prefix, or an unknown namespace,
// returns an error.
func (s *Store) Lookup(fullpath string) (any, error) {
	v, key, err := s.resolve(fullpath, false)
	if err != nil {
		return nil, err
	}

	return v.Get(key), nil
}

// Viper returns the underlying *viper.Viper for a namespace, or nil if the
// namespace is not loaded. Escape hatch for consumers that need Viper
// methods hex does not expose.
func (s *Store) Viper(namespace string) *viper.Viper {
	return s.namespaces[namespace]
}

// Schema returns the merged CUE schema value for a namespace, or the
// zero cue.Value when no schema was registered. Useful for doc
// generation or programmatic constraint inspection.
func (s *Store) Schema(namespace string) cue.Value {
	return s.schemas.schemaValue(namespace)
}

// Validate re-runs schema validation against the current in-memory
// values for a namespace. Runtime overrides via Set() bypass validation
// by default; call Validate to check them explicitly.
func (s *Store) Validate(namespace string) error {
	if s.schemas == nil || !s.schemas.hasSchema(namespace) {
		return nil
	}

	v, ok := s.namespaces[namespace]
	if !ok {
		return fmt.Errorf("config: unknown namespace %q", namespace)
	}

	return s.schemas.validate(namespace, v.AllSettings())
}

// -- Typed accessors -------------------------------------------------------
//
// Each accessor takes a dotted path "<namespace>.<key.path>", optionally
// prefixed as "<source>:<namespace>.<key.path>" to read one named Source
// layer's raw TOML. Get* accessors return (value, error): a valid path with an
// unset key yields the zero value and nil, while an unknown namespace or an
// unknown/malformed source prefix returns a validation error. String, Int,
// Bool, Float64, Duration, and StringSlice are compatibility wrappers that
// discard errors and return the zero value.

// GetString returns the string at path, or "" and nil when the path is valid
// but unset.
func (s *Store) GetString(fullpath string) (string, error) {
	v, key, err := s.resolve(fullpath, false)
	if err != nil {
		return "", err
	}

	return v.GetString(key), nil
}

// GetInt returns the int at path, or 0 and nil when the path is valid but
// unset.
func (s *Store) GetInt(fullpath string) (int, error) {
	v, key, err := s.resolve(fullpath, false)
	if err != nil {
		return 0, err
	}

	return v.GetInt(key), nil
}

// GetBool returns the bool at path, or false and nil when the path is valid
// but unset.
func (s *Store) GetBool(fullpath string) (bool, error) {
	v, key, err := s.resolve(fullpath, false)
	if err != nil {
		return false, err
	}

	return v.GetBool(key), nil
}

// GetFloat64 returns the float64 at path, or 0 and nil when the path is valid
// but unset.
func (s *Store) GetFloat64(fullpath string) (float64, error) {
	v, key, err := s.resolve(fullpath, false)
	if err != nil {
		return 0, err
	}

	return v.GetFloat64(key), nil
}

// GetDuration returns the time.Duration at path, parsed via time.ParseDuration
// on strings like "5s" or "1h30m", or 0 and nil when the path is valid but
// unset.
func (s *Store) GetDuration(fullpath string) (time.Duration, error) {
	v, key, err := s.resolve(fullpath, false)
	if err != nil {
		return 0, err
	}

	return v.GetDuration(key), nil
}

// GetStringSlice returns the []string at path, or nil and nil when the path is
// valid but unset.
func (s *Store) GetStringSlice(fullpath string) ([]string, error) {
	v, key, err := s.resolve(fullpath, false)
	if err != nil {
		return nil, err
	}

	return v.GetStringSlice(key), nil
}

// String returns the string at path, or "" if unset or invalid. It is a
// compatibility wrapper around GetString that discards path validation errors.
func (s *Store) String(fullpath string) string {
	value, _ := s.GetString(fullpath)

	return value
}

// Int returns the int at path, or 0 if unset or invalid. It is a compatibility
// wrapper around GetInt that discards path validation errors.
func (s *Store) Int(fullpath string) int {
	value, _ := s.GetInt(fullpath)

	return value
}

// Bool returns the bool at path, or false if unset or invalid. It is a
// compatibility wrapper around GetBool that discards path validation errors.
func (s *Store) Bool(fullpath string) bool {
	value, _ := s.GetBool(fullpath)

	return value
}

// Float64 returns the float64 at path, or 0 if unset or invalid. It is a
// compatibility wrapper around GetFloat64 that discards path validation errors.
func (s *Store) Float64(fullpath string) float64 {
	value, _ := s.GetFloat64(fullpath)

	return value
}

// Duration returns the time.Duration at path, parsed via time.ParseDuration
// on strings like "5s" or "1h30m", or 0 if unset or invalid. It is a
// compatibility wrapper around GetDuration that discards path validation
// errors.
func (s *Store) Duration(fullpath string) time.Duration {
	value, _ := s.GetDuration(fullpath)

	return value
}

// StringSlice returns the []string at path, or nil if unset or invalid. It is
// a compatibility wrapper around GetStringSlice that discards path validation
// errors.
func (s *Store) StringSlice(fullpath string) []string {
	value, _ := s.GetStringSlice(fullpath)

	return value
}

// Unmarshal decodes the value at path into target (a pointer). To unmarshal
// an entire namespace, pass "<namespace>" or "<source>:<namespace>".
func (s *Store) Unmarshal(fullpath string, target any) error {
	v, key, err := s.resolve(fullpath, true)
	if err != nil {
		return err
	}

	if key == "" {
		return v.Unmarshal(target)
	}

	return v.UnmarshalKey(key, target)
}

// Set overrides a value at runtime. Useful for tests; production paths should
// prefer files or env vars. An unprefixed path updates the merged view; a
// source-prefixed path updates that named source view only.
func (s *Store) Set(fullpath string, value any) error {
	v, key, err := s.resolve(fullpath, false)
	if err != nil {
		return err
	}

	v.Set(key, value)

	return nil
}
