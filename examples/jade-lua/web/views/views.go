// Package views embeds the Pug templates, layouts, partials, and colocated Lua
// component scripts for the jade-lua example.
package views

import "embed"

// Files holds the embedded files.
//
//go:embed all:*
var Files embed.FS
