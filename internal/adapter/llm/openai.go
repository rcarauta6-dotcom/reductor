// Package llm contém os adaptadores de provedores LLM.
package llm

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// OpenAI é o adaptador OpenAI-compatível (OpenAI, OpenRouter, locais).
type OpenAI struct {
	Provider string
	BaseURL  string
	APIKey   string
	Client   *http.Client // não-stream: Timeout aplicado
	// StreamClient serve streams SSE: sem Timeout no client (que cortaria
	// respostas longas); o deadline vem do contexto (streamTimeout).
	StreamClient *http.Client
	StreamTimeout time.Duration
}

// NewOpenAI monta o adaptador com timeouts de não-stream e de stream.
func NewOpenAI(provider, baseURL, apiKey string, timeout, streamTimeout time.Duration) *OpenAI {
	return &OpenAI{
		Provider:      provider,
		BaseURL:       baseURL,
		APIKey:        apiKey,
		Client:        &http.Client{Timeout: timeout},
		StreamClient:  &http.Client{},
		StreamTimeout: streamTimeout,
	}
}

// Name identifica o provedor na config.
func (p *OpenAI) Name() string { return p.Provider }

// ListModels busca GET {BaseURL}/models do upstream OpenAI-compatível.
// Retorna o corpo bruto (formato OpenAI) + status. Erros HTTP viram erro
// para o core aplicar o fallback de lista vazia.
func (p *OpenAI) ListModels(ctx context.Context) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.BaseURL+"/models", nil)
	if err != nil {
		return nil, 0, err
	}
	if p.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}
	client := p.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode >= 400 {
		return nil, resp.StatusCode, fmt.Errorf("upstream /models: %d", resp.StatusCode)
	}
	return body, resp.StatusCode, nil
}
