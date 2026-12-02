package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed index.html dist/app.js
var files embed.FS

func Handler() http.Handler {
	sub, _ := fs.Sub(files, ".")
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}
