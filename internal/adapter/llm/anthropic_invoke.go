package llm

import (
	"bufio"
	"context"
	"fmt"
	"io"
)

// Invoke repassa o corpo ao upstream e devolve corpo + status.
func (p *Anthropic) Invoke(ctx context.Context, rawBody []byte) ([]byte, int, error) {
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

// InvokeStream repassa eventos SSE (linhas "event:"/"data:") via sink.
func (p *Anthropic) InvokeStream(ctx context.Context, rawBody []byte, sink func([]byte)) error {
	resp, err := p.do(ctx, rawBody)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		sink(body)
		return fmt.Errorf("upstream: %d", resp.StatusCode)
	}
	s := bufio.NewScanner(resp.Body)
	for s.Scan() {
		sink([]byte(s.Text() + "\n"))
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return s.Err()
}
