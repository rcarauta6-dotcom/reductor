package http

import (
	"net/http"
	"time"

	"contextgraph/internal/core"
	"contextgraph/internal/logging"
)

// stream implementa o modo streaming (SSE) de /v1/chat/completions.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, p core.Provider, body []byte, task string) {
	start := time.Now()
	status := http.StatusOK
	body = withUsageFlag(body)
	var usage UsoTokens
	flusher, ok := w.(http.Flusher)
	if !ok {
		s.errorJSON(w, http.StatusInternalServerError, "fluxo não suportado")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	var written bool
	sink := func(ev []byte) {
		if !written && status < 400 {
			written = true
			w.WriteHeader(status)
		}
		if u, found := usageFromSSEEvent(ev); found {
			usage = u
		}
		if _, err := w.Write(ev); err != nil {
			return
		}
		if flusher != nil {
			flusher.Flush()
		}
	}

	streamErr := ""
	if err := p.InvokeStream(r.Context(), body, sink); err != nil {
		s.Log.Warn("stream abortado", "err", err)
		streamErr = err.Error()
	}
	logging.Emit(s.Log, logging.RequestEvent{
		Provider:         p.Name(),
		Status:           status,
		Streaming:        true,
		Started:          start,
		Model:            core.Model(body),
		Task:             task,
		Build:            s.Build,
		Err:              streamErr,
		PromptTokens:     usage.Prompt,
		CompletionTokens: usage.Completion,
		TotalTokens:      usage.Total,
	})
	// Status de erro sem corpo encaminhado (WriteHeader ainda não saiu).
	if !written && status >= 400 {
		w.WriteHeader(status)
	}
}
