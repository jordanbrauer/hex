// Package public embeds the hand-authored CSS and JS served by web.Static.
package public

import "embed"

// Files holds the embedded files.
//
//go:embed css js
var Files embed.FS
