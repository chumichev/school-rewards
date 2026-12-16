// Package api exposes the JSON HTTP API under /api and serves the embedded SPA.
package api

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/chumichev/school-rewards/internal/app"
)

type Server struct {
	App        *app.App
	Static     fs.FS
	PublicURL  string // optional fixed base URL for e-mailed links
	TrustProxy bool
	// Hooks for optional services; nil-safe.
	Services Services

	mux     *http.ServeMux
	limiter *rateLimiter
}

func New(a *app.App, static fs.FS, publicURL string, trustProxy bool, svc Services) *Server {
	s := &Server{App: a, Static: static, PublicURL: publicURL, TrustProxy: trustProxy, Services: svc, mux: http.NewServeMux(), limiter: newRateLimiter()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Frame-Options", "DENY")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.App.DB.PingContext(r.Context()); err != nil {
		writeErr(w, http.StatusServiceUnavailable, "db_down", "База недоступна")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleSPA serves built assets and falls back to index.html for client-side routes.
func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeErr(w, http.StatusNotFound, "not_found", "Нет такого метода API")
		return
	}
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if p == "" {
		p = "index.html"
	}
	if st, err := fs.Stat(s.Static, p); err != nil || st.IsDir() {
		p = "index.html"
	}
	if p == "index.html" || p == "sw.js" || p == "manifest.webmanifest" {
		w.Header().Set("Cache-Control", "no-cache")
	} else if strings.HasPrefix(p, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeFileFS(w, r, s.Static, p)
}
