package web

import (
	"embed"
	"io/fs"
)

//go:embed static/*
var embeddedFiles embed.FS

// StaticFS returns the embedded static Web UI filesystem (zero external CDN dependencies).
func StaticFS() (fs.FS, error) {
	return fs.Sub(embeddedFiles, "static")
}
