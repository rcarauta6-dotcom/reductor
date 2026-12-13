package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
)

// Invoke traduz o corpo OpenAI para Anthropic antes de enviar e
// traduz a resposta Anthropic de volta para OpenAI.
func (p *Anthropic) Invoke(ctx context.Context, rawBody []byte) ([]byte, int, error) {
	// Traduz OpenAI -> Anthropic (falha aberta: corpo original)
	anthropicBody, err := translateOpenAIToAnthropic(rawBody)
	if err != nil {
		anthropicBody = rawBody
	}

	resp, err := p.do(ctx, anthropicBody)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}

	if resp.StatusCode >= 500 {
		// Tenta converter erro Anthropic -> OpenAI para o corpo
		var ae anthropicErrorResponse
		if json.Unmarshal(body, &ae) == nil && ae.Type == "error" {
			body = translateAnthropicError(body)
		}
		return body, resp.StatusCode, fmt.Errorf("upstream: %d", resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		// 4xx: o corpo já está no formato de erro OpenAI — repassa com o
		// status original (mesmo contrato do adapter OpenAI).
		return translateAnthropicError(body), resp.StatusCode, nil
	}

	// Traduz resposta Anthropic -> OpenAI
	translated, err := translateAnthropicToOpenAI(body)
	if err != nil {
		// Fail-open: retorna o corpo original se a tradução falhar
		return body, resp.StatusCode, nil
	}
	return translated, resp.StatusCode, nil
}

// InvokeStream traduz o corpo OpenAI para Anthropic, depois traduz eventos
// SSE Anthropic (message_start/content_block_delta/...) para chunks OpenAI
// antes de entregar ao sink. O deadline de stream vem do contexto.
func (p *Anthropic) InvokeStream(ctx context.Context, rawBody []byte, sink func([]byte)) error {
	sctx, cancel := streamCtx(ctx, p.StreamTimeout)
	defer cancel()

	anthropicBody, err := translateOpenAIToAnthropic(rawBody)
	if err != nil {
		anthropicBody = rawBody
	}

	resp, err := p.doStream(sctx, anthropicBody)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		sink(append(body, '\n'))
		return fmt.Errorf("upstream: %d", resp.StatusCode)
	}

	// O http layer injeta stream_options.include_usage=true; honramos traduzindo
	// para chunk final de usage no estilo OpenAI.
	includeUsage := clientWantsUsage(rawBody)
	tr := newAnthropicStreamConverter(sink, includeUsage)

	s := bufio.NewScanner(resp.Body)
	s.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for s.Scan() {
		tr.Feed(s.Text())
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if err := s.Err(); err != nil {
		return err
	}
	tr.Close()
	return nil
}

func clientWantsUsage(rawBody []byte) bool {
	var m map[string]any
	if err := json.Unmarshal(rawBody, &m); err != nil {
		return false
	}
	if so, ok := m["stream_options"].(map[string]any); ok {
		if v, ok := so["include_usage"].(bool); ok && v {
			return true
		}
	}
	return false
}
