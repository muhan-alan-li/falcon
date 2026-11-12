// Package web provides the server-rendered web client.
package web

import (
	"net/http"

	"github.com/muhan-alan-li/falcon/internal/db"
)

// New returns the web handler. It serves all paths that are not /api/v1.
func New(st *db.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "web client is not implemented", http.StatusNotImplemented)
	})
}
