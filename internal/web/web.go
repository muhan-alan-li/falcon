// Package web serves the built React client.
package web

import (
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"

	webassets "github.com/muhan-alan-li/falcon/web"
)

type server struct {
	files      fs.FS
	fileServer http.Handler
	index      []byte
}

// New returns the handler for the browser client. It serves the React build.
// Client routes fall back to index.html. API routes do not pass through here.
func New() http.Handler {
	s, err := newServer()
	if err != nil {
		panic(fmt.Sprintf("web: %v", err))
	}
	return s
}

func newServer() (*server, error) {
	dist, err := fs.Sub(webassets.FS, "dist")
	if err != nil {
		return nil, err
	}
	index, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		return nil, err
	}
	return &server{
		files:      dist,
		fileServer: http.FileServer(http.FS(dist)),
		index:      index,
	}, nil
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	cleaned := path.Clean("/" + r.URL.Path)
	if strings.HasPrefix(cleaned, "/api/") {
		http.NotFound(w, r)
		return
	}
	if cleaned == "/" {
		s.serveIndex(w, r)
		return
	}
	if s.serveFile(w, r, cleaned) {
		return
	}
	if cleaned == "/assets" || strings.HasPrefix(cleaned, "/assets/") ||
		path.Ext(cleaned) != "" {
		http.NotFound(w, r)
		return
	}
	s.serveIndex(w, r)
}

// serveFile serves one embedded file. It returns false when the file is absent.
func (s *server) serveFile(w http.ResponseWriter, r *http.Request, cleaned string) bool {
	relative := strings.TrimPrefix(cleaned, "/")
	info, err := fs.Stat(s.files, relative)
	if err != nil || info.IsDir() {
		return false
	}
	if strings.HasPrefix(cleaned, "/assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	s.fileServer.ServeHTTP(w, r)
	return true
}

func (s *server) serveIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(s.index)
}
