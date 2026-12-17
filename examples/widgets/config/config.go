// Package config owns the embedded application configuration files consumed by
// the config provider.
package config

import "embed"

//go:embed *.toml *.cue
var Files embed.FS

// EnvMapFile is the path inside Files to the env-var binding YAML. Empty means
// no env-var overrides are wired.
const EnvMapFile = ""
