// Package views embeds the Pug templates and Lua data file for the jade-lua
// example.
package views

import "embed"

// Files holds the embedded views files.
//
//go:embed all:*
var Files embed.FS
