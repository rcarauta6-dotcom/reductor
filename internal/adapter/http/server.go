// Package http: entrada HTTP do proxy (chi, SSE nativo).
package http

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"contextgraph/internal/core"
)

// Server agrupa o caso de uso e o router.
type Server struct {
	IC    *core.InterceptorRequisicao
	Log   *slog.Logger
	Build string
	R     chi.Router
}

// New monta o router com as rotas públicas.
func New(ic *core.InterceptorRequisicao, log *slog.Logger, build string) *Server {
	s := &Server{IC: ic, Log: log, Build: build}
	r := chi.NewRouter()
	r.Get("/healthz", s.healthz)
	r.Post("/v1/chat/completions", s.chat)
	s.R = r
	return s
}

// Handler expõe o router protegido por recoverer (EC-04).
func (s *Server) Handler() http.Handler {
	return WithRecoverer(s.R, func(msg string) { s.Log.Warn(msg) })
}

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func (s *Server) errorJSON(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"message": msg}})
}
