// Package views embeds the Pug templates for the pug example.
package views

import "embed"

// Files holds the embedded views files.
//
//go:embed all:*
var Files embed.FS
