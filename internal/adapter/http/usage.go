package http

import (
	"bytes"
	"encoding/json"
)

// UsoTokens é o campo usage canônico (OpenAI e compatíveis).
type UsoTokens struct {
	Prompt     int `json:"prompt_tokens"`
	Completion int `json:"completion_tokens"`
	Total      int `json:"total_tokens"`
}

// parseUsage extrai usage de um corpo JSON de resposta (modo não-streaming).
func parseUsage(body []byte) UsoTokens {
	var m struct {
		Usage UsoTokens `json:"usage"`
	}
	_ = json.Unmarshal(body, &m)
	return m.Usage
}

// withUsageFlag injeta stream_options.include_usage=true quando ausente,
// para o upstream incluir o chunk final de usage no streaming.
// Preserva um stream_options existente; qualquer falha devolve o corpo original.
func withUsageFlag(raw []byte) []byte {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return raw
	}
	if so, ok := m["stream_options"].(map[string]any); ok {
		if v, _ := so["include_usage"].(bool); v {
			return raw
		}
		so["include_usage"] = true
	} else {
		m["stream_options"] = map[string]any{"include_usage": true}
	}
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}

// usageFromSSEEvent extrai usage de um evento SSE "data: {...}".
func usageFromSSEEvent(ev []byte) (UsoTokens, bool) {
	line := bytes.TrimSpace(ev)
	if !bytes.HasPrefix(line, []byte("data:")) {
		return UsoTokens{}, false
	}
	payload := bytes.TrimSpace(line[len("data:"):])
	if len(payload) == 0 || payload[0] != '{' {
		return UsoTokens{}, false
	}
	var m struct {
		Usage UsoTokens `json:"usage"`
	}
	if err := json.Unmarshal(payload, &m); err != nil {
		return UsoTokens{}, false
	}
	if m.Usage == (UsoTokens{}) {
		return UsoTokens{}, false
	}
	return m.Usage, true
}
