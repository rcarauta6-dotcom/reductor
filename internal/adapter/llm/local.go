package llm

import (
	"context"
	"time"
)

// Local reusa o adaptador OpenAI-compatível para endpoints locais
// (Ollama, llama.cpp, etc.) apontando base_url local (decisão D-04).
type Local struct {
	*OpenAI
}

// NewLocal monta um provedor local com timeouts de não-stream e de stream.
func NewLocal(baseURL string, timeout, streamTimeout time.Duration) *Local {
	return &Local{OpenAI: NewOpenAI("local", baseURL, "", timeout, streamTimeout)}
}

// Name identifica o provedor local.
func (p *Local) Name() string { return "local" }

// Invoke / InvokeStream herdados de *OpenAI (pass-through idêntico).
func (p *Local) Invoke(ctx context.Context, raw []byte) ([]byte, int, error) {
	return p.OpenAI.Invoke(ctx, raw)
}

func (p *Local) InvokeStream(ctx context.Context, raw []byte, sink func([]byte)) error {
	return p.OpenAI.InvokeStream(ctx, raw, sink)
}
