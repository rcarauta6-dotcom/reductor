// Package llm contém os adaptadores de provedores LLM.
package llm

import (
	"net/http"
	"time"
)

// OpenAI é o adaptador OpenAI-compatível (OpenAI, OpenRouter, locais).
type OpenAI struct {
	Provider string
	BaseURL  string
	APIKey   string
	Client   *http.Client
}

// NewOpenAI monta o adaptador com timeout de não-stream.
func NewOpenAI(provider, baseURL, apiKey string, timeout time.Duration) *OpenAI {
	return &OpenAI{Provider: provider, BaseURL: baseURL, APIKey: apiKey, Client: &http.Client{Timeout: timeout}}
}

// Name identifica o provedor na config.
func (p *OpenAI) Name() string { return p.Provider }
