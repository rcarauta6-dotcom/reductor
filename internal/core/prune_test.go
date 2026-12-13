package core

import (
	"encoding/json"
	"strings"
	"testing"

	"contextgraph/internal/config"
)

func body(t *testing.T, content []string, extra string) []byte {
	t.Helper()
	msgs := make([]map[string]any, 0, len(content))
	for i, c := range content {
		role := "user"
		if i == 0 {
			role = "system"
		}
		msgs = append(msgs, map[string]any{"role": role, "content": c})
	}
	body := map[string]any{
		"model":    "agnes-2.5-flash",
		"messages": msgs,
	}
	if extra != "" {
		json.Unmarshal([]byte(extra), &body)
	}
	out, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return out
}

func totalContent(body []byte) int {
	var m struct {
		Messages []struct {
			Content string `json:"content"`
		} `json:"messages"`
	}
	if json.Unmarshal(body, &m) != nil {
		return 0
	}
	total := 0
	for _, msg := range m.Messages {
		total += len([]rune(msg.Content))
	}
	return total
}

func TestPruneReducesLongContext(t *testing.T) {
	old := strings.Repeat("contexto antigo repetido ", 200) // ~6600 runas
	raw := body(t, []string{"sistema", old, "pergunta atual"}, `{"temperature":0.1}`)
	out, changed := PruneBody(raw, config.Reduce{Enabled: true, Percent: 60, ThresholdTokens: 10, KeepSystem: true, KeepRecent: 1})
	if !changed {
		t.Fatal("esperava redução")
	}
	if totalContent(out) >= totalContent(raw) {
		t.Fatalf("não reduziu: antes=%d depois=%d", totalContent(raw), totalContent(out))
	}
	// system preservado e campo extra (temperature) intacto
	var m struct {
		Temperature *float64 `json:"temperature"`
		Messages    []struct {
			Role string `json:"role"`
		} `json:"messages"`
	}
	if json.Unmarshal(out, &m) != nil {
		t.Fatalf("json inválido: %s", out)
	}
	if m.Temperature == nil {
		t.Fatal("campo 'temperature' perdido na poda")
	}
	if len(m.Messages) == 0 || m.Messages[0].Role != "system" {
		t.Fatal("system não preservado / não é a primeira mensagem")
	}
}

func TestPruneShortPromptUntouched(t *testing.T) {
	raw := body(t, []string{"sistema", "quanto é 17 x 24?"}, "")
	out, changed := PruneBody(raw, config.Reduce{Enabled: true, Percent: 60, ThresholdTokens: 500, KeepSystem: true, KeepRecent: 1})
	if changed {
		t.Fatalf("prompt curto não deveria mudar: %s", out)
	}
}

func TestPruneDisabledUntouched(t *testing.T) {
	old := strings.Repeat("contexto ", 500)
	raw := body(t, []string{"sistema", old, "pergunta"}, "")
	_, changed := PruneBody(raw, config.Reduce{Enabled: false, Percent: 90, ThresholdTokens: 1})
	if changed {
		t.Fatal("reduce desligado não deve mudar o corpo")
	}
}

func TestPruneFailOpenOnNonJSON(t *testing.T) {
	out, changed := PruneBody([]byte("isso não é json"), config.Reduce{Enabled: true, Percent: 50})
	if changed {
		t.Fatal("corpo inválido deveria ser devolvido sem mudança")
	}
	if string(out) != "isso não é json" {
		t.Fatal("corpo inválido foi alterado")
	}
}
