// Package web embeds the fixture's views and static assets.
package web

import "embed"

// Files holds views and public static files.
//
//go:embed views public
var Files embed.FS
