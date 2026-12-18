package server

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

// staticFiles serves the built frontend in dir.
//
//   - A file in dir is served as it is.
//   - An address whose last part has no extension (/users, /users/42/edit)
//     gets index.html: it is one of the frontend's own pages.
//   - Anything else is 404, so a missing script is not answered with HTML.
//   - Nothing outside dir is served: paths are cleaned, and dir is opened
//     with os.Root, which also refuses symbolic links that lead out of it.
//   - /api/, /auth/, /healthz, and /readyz are never served from dir, so
//     the backend's own 404s stay as they are.
func staticFiles(dir string) (http.Handler, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("STATIC_DIR: %w", err)
	}
	files := root.FS()
	if !isFile(files, "index.html") {
		return nil, fmt.Errorf("STATIC_DIR: %s has no index.html", dir)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		urlPath := path.Clean("/" + r.URL.Path)
		if backendPath(urlPath) {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(urlPath, "/")
		switch {
		case name != "" && isFile(files, name):
		case path.Ext(name) == "":
			name = "index.html"
		default:
			http.NotFound(w, r)
			return
		}
		serveFile(w, r, files, name)
	}), nil
}

// backendPath reports whether urlPath belongs to the backend, not to the
// frontend.
func backendPath(urlPath string) bool {
	switch {
	case urlPath == "/api", strings.HasPrefix(urlPath, "/api/"),
		urlPath == "/auth", strings.HasPrefix(urlPath, "/auth/"),
		urlPath == "/healthz", urlPath == "/readyz":
		return true
	}
	return false
}

func isFile(files fs.FS, name string) bool {
	info, err := fs.Stat(files, name)
	return err == nil && info.Mode().IsRegular()
}

func serveFile(w http.ResponseWriter, r *http.Request, files fs.FS, name string) {
	f, err := files.Open(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	content, ok := f.(io.ReadSeeker) // *os.File from os.Root
	if !ok {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	if name == "index.html" {
		// The page names the current build's scripts; a cached copy would
		// load an old build after a deploy.
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, name, info.ModTime(), content)
}
