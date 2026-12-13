package http

import (
	"net/http"

	"contextgraph/internal/core"
)

// models implementa GET /v1/models (lista OpenAI-compatível).
func (s *Server) models(w http.ResponseWriter, r *http.Request) {
	body, status, err := s.IC.ListModels(r.Context())
	if err != nil {
		s.errorJSON(w, status, "falha ao listar modelos: "+err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(core.SanitizeModelList(body))
}
