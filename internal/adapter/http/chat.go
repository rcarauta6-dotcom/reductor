package http

import (
	"io"
	"net/http"
	"time"

	"contextgraph/internal/core"
	"contextgraph/internal/logging"
)

// chat implementa POST /v1/chat/completions (JSON e SSE).
func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		s.errorJSON(w, http.StatusBadRequest, "corpo ilegível")
		return
	}
	if err := s.IC.ValidarJSON(raw); err != nil {
		s.errorJSON(w, http.StatusBadRequest, "json inválido")
		return
	}
	prov, err := s.IC.ProvedorPara(core.Model(raw))
	if err != nil {
		s.errorJSON(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	body := s.IC.AplicarPipeline(r.Context(), raw)
	task := r.Header.Get("X-CG-Task")
	if core.StreamFlag(body) {
		s.stream(w, r, prov, body, task)
		return
	}
	out, status, err := prov.Invoke(r.Context(), body)
	final := status
	errStr := ""
	if err != nil {
		final = translateStatus(status, err)
		errStr = err.Error()
		s.errorJSON(w, final, "falha no provedor: "+err.Error())
	} else {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(out)
	}
	logging.Emit(s.Log, logging.RequestEvent{
		Provider:         prov.Name(),
		Status:           final,
		Streaming:        false,
		Started:          start,
		Model:            core.Model(body),
		Task:             task,
		Build:            s.Build,
		Err:              errStr,
		PromptTokens:     parseUsage(out).Prompt,
		CompletionTokens: parseUsage(out).Completion,
		TotalTokens:      parseUsage(out).Total,
	})
}
