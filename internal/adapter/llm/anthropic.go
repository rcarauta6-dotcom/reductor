package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Anthropic é o adaptador nativo (endpoint /messages) com tradução
// OpenAI -> Anthropic no corpo da requisição e Anthropic -> OpenAI na resposta.
type Anthropic struct {
	APIKey  string
	BaseURL string
	Version string
	Client  *http.Client // não-stream: Timeout aplicado
	// StreamClient serve streams SSE: sem Timeout global; deadline via contexto.
	StreamClient  *http.Client
	StreamTimeout time.Duration
}

// NewAnthropic monta o adaptador com version header e timeouts.
// baseURL vazio usa a API nativa (https://api.anthropic.com).
func NewAnthropic(apiKey, baseURL string, timeout, streamTimeout time.Duration) *Anthropic {
	return &Anthropic{
		APIKey:        apiKey,
		BaseURL:       baseURL,
		Version:       anthropicVersion,
		Client:        &http.Client{Timeout: timeout},
		StreamClient:  &http.Client{},
		StreamTimeout: streamTimeout,
	}
}

// Name identifica o provedor.
func (p *Anthropic) Name() string { return "anthropic" }

func (p *Anthropic) do(ctx context.Context, raw []byte) (*http.Response, error) {
	return doAnthropicRequest(ctx, p.Client, p.APIKey, p.BaseURL, raw)
}

// doStream executa o POST de streaming sem Timeout global; o deadline
// vai no contexto (streamTimeout quando > 0), igual ao adapter OpenAI.
func (p *Anthropic) doStream(ctx context.Context, raw []byte) (*http.Response, error) {
	if p.StreamClient == nil {
		p.StreamClient = &http.Client{}
	}
	return doAnthropicRequest(ctx, p.StreamClient, p.APIKey, p.BaseURL, raw)
}

// ListModels busca GET .../v1/models do upstream Anthropic-compatível
// e traduz para o formato OpenAI (data: [{id, object, created, owned_by}]).
func (p *Anthropic) ListModels(ctx context.Context) ([]byte, int, error) {
	url := modelsEndpoint(p.BaseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	if p.APIKey != "" {
		req.Header.Set("x-api-key", p.APIKey)
	}
	req.Header.Set("anthropic-version", p.Version)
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
	// Anthropic: {"data":[{"id":"...","type":"model",...}], ...}
	// OpenAI:     {"data":[{"id":"...","object":"model","created":0,"owned_by":"..."}]}
	var raw struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, resp.StatusCode, err
	}
	out := make([]map[string]any, 0, len(raw.Data))
	for _, m := range raw.Data {
		id := ""
		if v, ok := m["id"].(string); ok {
			id = v
		}
		out = append(out, map[string]any{
			"id":       id,
			"object":   "model",
			"created":  0,
			"owned_by": "anthropic",
		})
	}
	b, err := json.Marshal(map[string]any{"object": "list", "data": out})
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return b, resp.StatusCode, nil
}

// modelsEndpoint resolve a URL de listagem de modelos a partir do base_url:
// base terminada em /v1 recebe /models; outra base recebe /v1/models.
func modelsEndpoint(baseURL string) string {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if b == "" {
		return "https://api.anthropic.com/v1/models"
	}
	if strings.HasSuffix(b, "/v1") {
		return b + "/models"
	}
	return b + "/v1/models"
}
