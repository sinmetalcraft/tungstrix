// Package ui embeds the built React SPA produced by `npm run build`.
//
// The dist/ directory is generated; only its existence (with at least one
// file) is required for `go build` to succeed. Run `npm install && npm run
// build` from web/ui before building the Go binary for a real release.
package ui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var distFS embed.FS

// Dist returns the embedded SPA bundle rooted at dist/.
func Dist() (fs.FS, error) {
	return fs.Sub(distFS, "dist")
}
