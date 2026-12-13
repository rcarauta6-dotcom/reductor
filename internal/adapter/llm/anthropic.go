package llm

import (
	"context"
	"net/http"
	"time"
)

// Anthropic é o adaptador nativo (endpoint /messages) com tradução
// OpenAI -> Anthropic no corpo da requisição e Anthropic -> OpenAI na resposta.
type Anthropic struct {
	APIKey  string
	BaseURL string
	Version string
	Client  *http.Client
}

// NewAnthropic monta o adaptador com version header e timeout.
// baseURL vazio usa a API nativa (https://api.anthropic.com).
func NewAnthropic(apiKey, baseURL string, timeout time.Duration) *Anthropic {
	return &Anthropic{APIKey: apiKey, BaseURL: baseURL, Version: anthropicVersion, Client: &http.Client{Timeout: timeout}}
}

// Name identifica o provedor.
func (p *Anthropic) Name() string { return "anthropic" }

func (p *Anthropic) do(ctx context.Context, raw []byte) (*http.Response, error) {
	return doAnthropicRequest(ctx, p.Client, p.APIKey, p.BaseURL, raw)
}
