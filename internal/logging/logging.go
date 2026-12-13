// Package logging fornece o logger JSON (slog) do proxy.
// Regra dura: um evento estruturado por requisição (duração, provedor,
// status) e NUNCA conteúdo de mensagens.
package logging

import (
	"log/slog"
	"os"
	"time"
)

// New devolve o logger JSON da aplicação em nível configurado.
func New(level string) *slog.Logger {
	var lvl slog.Level
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: lvl}))
}

// RequestEvent agrupa os campos fixos de um evento de requisição.
type RequestEvent struct {
	Provider         string
	Status           int
	Streaming        bool
	Started          time.Time
	FailOpen         bool
	Model            string
	Task             string
	Build            string
	Err              string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// Emit escreve o evento de requisição (sem conteúdo de mensagens).
func Emit(l *slog.Logger, ev RequestEvent) {
	durationMs := time.Since(ev.Started).Milliseconds()
	attrs := []any{
		"provider", ev.Provider,
		"status", ev.Status,
		"duration_ms", durationMs,
		"streaming", ev.Streaming,
	}
	if ev.Model != "" {
		attrs = append(attrs, "model", ev.Model)
	}
	if ev.Task != "" {
		attrs = append(attrs, "task", ev.Task)
	}
	if ev.Build != "" {
		attrs = append(attrs, "build", ev.Build)
	}
	if ev.PromptTokens > 0 || ev.CompletionTokens > 0 || ev.TotalTokens > 0 {
		attrs = append(attrs,
			"prompt_tokens", ev.PromptTokens,
			"completion_tokens", ev.CompletionTokens,
			"total_tokens", ev.TotalTokens,
		)
	}
	if ev.Err != "" {
		attrs = append(attrs, "error", ev.Err)
	}
	if ev.FailOpen {
		attrs = append(attrs, "fail_open", true)
	}
	l.Info("requisicao", attrs...)
}
