// Package app holds the Sidecar app: a small web page, served by Sidecar
// itself, for setting it up and keeping an eye on it in any browser.
package app

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed static
var files embed.FS

// Handler serves the app's files, with paths relative to the app's root.
func Handler() http.Handler {
	sub, err := fs.Sub(files, "static")
	if err != nil {
		panic(err)
	}
	return http.FileServer(http.FS(sub))
}
