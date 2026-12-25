// Package web holds the built frontend. Its sources are in src/; "make ui"
// builds them into dist/, which is not in Git.
package web

import (
	"embed"
	"io/fs"
)

// all: because a checkout without a build has only .gitkeep in it.
//
//go:embed all:dist
var dist embed.FS

// Dist is the built frontend: index.html and assets/.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
