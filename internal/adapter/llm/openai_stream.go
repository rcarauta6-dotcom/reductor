package llm

import (
	"bufio"
	"context"
	"fmt"
	"io"
)

// InvokeStream repassa e entrega eventos SSE via sink em tempo real.
// O deadline de stream vem do contexto (config stream timeout quando > 0).
func (p *OpenAI) InvokeStream(ctx context.Context, rawBody []byte, sink func([]byte)) error {
	sctx, cancel := streamCtx(ctx, p.StreamTimeout)
	defer cancel()

	resp, err := p.doStream(sctx, rawBody)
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
	s.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for s.Scan() {
		sink([]byte(s.Text() + "\n"))
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return s.Err()
}
