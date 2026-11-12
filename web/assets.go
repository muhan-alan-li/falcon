// Package webassets embeds the HTML templates and static files in the binary.
package webassets

import "embed"

// FS holds the templates and static files.
//
//go:embed templates static
var FS embed.FS
