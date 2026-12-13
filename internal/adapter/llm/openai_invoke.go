package llm

import (
	"context"
	"fmt"
	"io"
)

// Invoke repassa o corpo bruto ao upstream e devolve corpo + status.
func (p *OpenAI) Invoke(ctx context.Context, rawBody []byte) ([]byte, int, error) {
	resp, err := p.do(ctx, rawBody)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode >= 500 {
		return body, resp.StatusCode, fmt.Errorf("upstream: %d", resp.StatusCode)
	}
	return body, resp.StatusCode, nil
}
