// Package core contém as portas e o caso de uso do proxy (hexagonal).
// A Parte 1 é pass-through: o pipeline é no-op e fail-open.
package core

import "context"

// ChatRequest é o envelope canônico do proxy sobre chat completions.
type ChatRequest struct {
	Model    string          `json:"model"`
	Stream   bool            `json:"stream"`
	Messages  []Message       `json:"messages"`
}

// Message preserva conteúdo heterogêneo (string ou array multipart).
type Message struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

// Provider é a porta para adaptadores de LLM.
type Provider interface {
	// Name identifica o provedor (ex.: "openai", "anthropic", "local").
	Name() string
	// Invoke repassa o corpo bruto ao upstream e devolve corpo bruto + status.
	Invoke(ctx context.Context, rawBody []byte) (body []byte, status int, err error)
	// InvokeStream repassa o corpo bruto e entrega eventos SSE via sink
	// em tempo real. O cancelamento de ctx propaga para o upstream.
	InvokeStream(ctx context.Context, rawBody []byte, sink func(event []byte)) error
}

// Pipeline é a porta onde a compressão (Parte 3) será plugada.
// A Parte 1 usa NoopPipeline; qualquer erro interno deve ser fail-open.
type Pipeline interface {
	// Transform devolve o corpo a enviar ao upstream (Parte 1: idêntico).
	Transform(ctx context.Context, req []byte) ([]byte, error)
}

// NoopPipeline é a implementação trivial da Parte 1.
type NoopPipeline struct{}

// Transform da Parte 1 é identidade: nenhum LLM interno, nenhum custo.
func (NoopPipeline) Transform(_ context.Context, req []byte) ([]byte, error) {
	return req, nil
}
