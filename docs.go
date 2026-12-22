package main

import (
	"embed"
	"io/fs"
)

//go:embed docs/*.md
var docsFiles embed.FS

// docs are the pages under docs/, served at /docs.
func docs() fs.FS {
	sub, err := fs.Sub(docsFiles, "docs")
	if err != nil {
		panic(err)
	}
	return sub
}
