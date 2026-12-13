package llm

import (
	"bytes"
	"context"
	"net/http"
)

// do executa o POST no endpoint de chat completions do upstream.
func (p *OpenAI) do(ctx context.Context, raw []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}
	return p.Client.Do(req)
}
