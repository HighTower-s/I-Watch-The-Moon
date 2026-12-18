// Package webui embeds the built Next.js static export. Run backend/scripts/build-ui.ps1 to fill dist/.
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS returns the built UI with dist/ as its root.
func FS() (fs.FS, error) { return fs.Sub(dist, "dist") }
