// Package config embeds the parity fixture application's configuration files.
package config

import "embed"

// EnvMapFile is the env binding YAML inside Files.
const EnvMapFile = "env.yaml"

// Files holds the app-owned config layers (project defaults and env bindings).
//
//go:embed *.toml env.yaml
var Files embed.FS
