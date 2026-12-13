package llm

import (
	"bytes"
	"context"
	"net/http"
	"time"
)

// do executa o POST no endpoint de chat completions do upstream.
func (p *OpenAI) do(ctx context.Context, raw []byte) (*http.Response, error) {
	return p.doWithClient(ctx, raw, p.Client)
}

// doStream executa o POST de streaming com cliente sem Timeout global;
// o deadline vai no contexto (streamTimeout quando > 0).
func (p *OpenAI) doStream(ctx context.Context, raw []byte) (*http.Response, error) {
	
	return p.doWithClient(ctx, raw, p.streamClient())
}

func (p *OpenAI) streamClient() *http.Client {
	if p.StreamClient == nil {
		p.StreamClient = &http.Client{}
	}
	return p.StreamClient
}

func (p *OpenAI) doWithClient(ctx context.Context, raw []byte, client *http.Client) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}
	return client.Do(req)
}

// streamCtx devolve contexto com deadline de stream quando configurado.
// Quem chamou deve chamar o cancel retornado após o fim do request.
func streamCtx(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, timeout)
}
