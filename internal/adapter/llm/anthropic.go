package llm

import (
	"bytes"
	"context"
	"net/http"
	"time"
)

// Anthropic é o adaptador nativo (endpoint /messages). A Parte 1
// faz pass-through do corpo: tradução OpenAI↔Anthropic fica para evolução.
type Anthropic struct {
	APIKey string
	Version string
	Client *http.Client
}

// NewAnthropic monta o adaptador com version header e timeout.
func NewAnthropic(apiKey string, timeout time.Duration) *Anthropic {
	return &Anthropic{APIKey: apiKey, Version: "2023-06-01", Client: &http.Client{Timeout: timeout}}
}

// Name identifica o provedor.
func (p *Anthropic) Name() string { return "anthropic" }

func (p *Anthropic) do(ctx context.Context, raw []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.anthropic.com/v1/messages", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.APIKey)
	req.Header.Set("anthropic-version", p.Version)
	return p.Client.Do(req)
}
