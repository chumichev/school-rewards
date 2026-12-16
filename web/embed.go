// Package web embeds the built SPA (web/dist). The Svelte app is built into dist
// before `go build`; a placeholder page ships until the UI lands.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the built frontend files.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
