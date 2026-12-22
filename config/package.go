package config

import (
	"sync/atomic"
	"time"

	"github.com/spf13/viper"
)

// Package-level convenience mirrors the pattern where
// callers do `config.String("database.dsn")` or
// `config.String("hex:database.dsn")` without threading a *Store around. The
// default store is set by SetDefault (typically from a service provider during
// Register) and read atomically so concurrent access from long-running
// processes is safe.

//nolint:gochecknoglobals // package-level default store is the whole point
var defaultStore atomic.Pointer[Store]

// SetDefault installs s as the package-level default. Subsequent calls to the
// package-level accessors delegate to s. Safe to call at any time; typically
// invoked once from a config provider's Register hook.
func SetDefault(s *Store) { defaultStore.Store(s) }

// Default returns the current package-level Store, or nil if SetDefault has
// not been called.
func Default() *Store { return defaultStore.Load() }

// GetString returns the string at path in the default store. Returns errNoDefault
// when no default store is set.
func GetString(path string) (string, error) {
	if s := defaultStore.Load(); s != nil {
		return s.GetString(path)
	}

	return "", errNoDefault
}

// GetInt returns the int at path in the default store. Returns errNoDefault
// when no default store is set.
func GetInt(path string) (int, error) {
	if s := defaultStore.Load(); s != nil {
		return s.GetInt(path)
	}

	return 0, errNoDefault
}

// GetBool returns the bool at path in the default store. Returns errNoDefault
// when no default store is set.
func GetBool(path string) (bool, error) {
	if s := defaultStore.Load(); s != nil {
		return s.GetBool(path)
	}

	return false, errNoDefault
}

// GetFloat64 returns the float64 at path in the default store. Returns
// errNoDefault when no default store is set.
func GetFloat64(path string) (float64, error) {
	if s := defaultStore.Load(); s != nil {
		return s.GetFloat64(path)
	}

	return 0, errNoDefault
}

// GetDuration returns the duration at path in the default store. Returns
// errNoDefault when no default store is set.
func GetDuration(path string) (time.Duration, error) {
	if s := defaultStore.Load(); s != nil {
		return s.GetDuration(path)
	}

	return 0, errNoDefault
}

// GetStringSlice returns the []string at path in the default store. Returns
// errNoDefault when no default store is set.
func GetStringSlice(path string) ([]string, error) {
	if s := defaultStore.Load(); s != nil {
		return s.GetStringSlice(path)
	}

	return nil, errNoDefault
}

// String returns the string at path in the default store, or "" if unset,
// invalid, or no default is set. It is a compatibility wrapper around
// GetString that discards path validation errors.
func String(path string) string {
	value, _ := GetString(path)

	return value
}

// Int returns the int at path in the default store, or 0 if unset, invalid, or
// no default is set. It is a compatibility wrapper around GetInt that discards
// path validation errors.
func Int(path string) int {
	value, _ := GetInt(path)

	return value
}

// Bool returns the bool at path in the default store, or false if unset,
// invalid, or no default is set. It is a compatibility wrapper around GetBool
// that discards path validation errors.
func Bool(path string) bool {
	value, _ := GetBool(path)

	return value
}

// Float64 returns the float64 at path in the default store, or 0 if unset,
// invalid, or no default is set. It is a compatibility wrapper around
// GetFloat64 that discards path validation errors.
func Float64(path string) float64 {
	value, _ := GetFloat64(path)

	return value
}

// Duration returns the duration at path in the default store, or 0 if unset,
// invalid, or no default is set. It is a compatibility wrapper around
// GetDuration that discards path validation errors.
func Duration(path string) time.Duration {
	value, _ := GetDuration(path)

	return value
}

// StringSlice returns the []string at path in the default store, or nil if
// unset, invalid, or no default is set. It is a compatibility wrapper around
// GetStringSlice that discards path validation errors.
func StringSlice(path string) []string {
	value, _ := GetStringSlice(path)

	return value
}

// Has reports whether path is set in the default store.
func Has(path string) bool {
	if s := defaultStore.Load(); s != nil {
		return s.Has(path)
	}

	return false
}

// Lookup returns the value at path in the default store and surfaces path
// validation errors such as an unknown or malformed source prefix. Returns
// errNoDefault when no default store is set.
func Lookup(path string) (any, error) {
	if s := defaultStore.Load(); s != nil {
		return s.Lookup(path)
	}

	return nil, errNoDefault
}

// Unmarshal decodes path into target using the default store. Returns an
// error if no default has been set.
func Unmarshal(path string, target any) error {
	if s := defaultStore.Load(); s != nil {
		return s.Unmarshal(path, target)
	}

	return errNoDefault
}

// Set overrides a value in the default store. Returns an error if no default
// has been set or the namespace is unknown.
func Set(path string, value any) error {
	if s := defaultStore.Load(); s != nil {
		return s.Set(path, value)
	}

	return errNoDefault
}

// ViperFor returns the raw *viper.Viper for a namespace in the default store.
// Escape hatch. Returns nil if there is no default or no such namespace.
func ViperFor(namespace string) *viper.Viper {
	if s := defaultStore.Load(); s != nil {
		return s.Viper(namespace)
	}

	return nil
}

// Namespaces returns the sorted namespace list from the default store, or nil.
func Namespaces() []string {
	if s := defaultStore.Load(); s != nil {
		return s.Namespaces()
	}

	return nil
}

// errNoDefault is returned by error-returning package-level funcs when no
// default has been installed.
var errNoDefault = configError("config: no default store set (call config.SetDefault)")

type configError string

func (e configError) Error() string { return string(e) }
