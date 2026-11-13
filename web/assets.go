// Package webassets embeds the built React client in the binary.
package webassets

import "embed"

// FS holds the production client in dist.
//
//go:embed all:dist
var FS embed.FS
