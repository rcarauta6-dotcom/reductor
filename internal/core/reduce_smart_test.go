package core

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"contextgraph/internal/config"
)

func TestSmartDedupRepeatedContext(t *testing.T) {
	old := strings.Repeat("linha repetida de contexto\n", 50)
	raw := body(t, []string{"sistema", old, "pergunta final"}, "")
	out, changed := ReduceRaw(raw, config.Reduce{
		Enabled: true, Mode: "smart", Percent: 20,
		ThresholdTokens: 10, KeepSystem: true, KeepRecent: 1,
	})
	if !changed {
		t.Fatal("esperava reducao")
	}
	var m struct {
		Messages []struct {
			Content string `json:"content"`
		} `json:"messages"`
	}
	if json.Unmarshal(out, &m) != nil {
		t.Fatalf("json invalido: %s", out)
	}
	cnt := 0
	for _, msg := range m.Messages {
		cnt += strings.Count(msg.Content, "linha repetida de contexto")
	}
	if cnt != 1 {
		t.Fatalf("dedup nao colapsou repeticoes: apareceu %d vezes", cnt)
	}
}

func TestSmartAggressiveKeepsRareToken(t *testing.T) {
	lines := make([]string, 0, 61)
	for i := 0; i < 60; i++ {
		lines = append(lines, fmt.Sprintf("frase de preenchimento generico numero %d", i))
	}
	lines = append(lines, "destaque: ParseConfig valida timeout_max")
	raw := body(t, []string{"sistema", strings.Join(lines, "\n"), "resuma em poucas palavras"}, "")
	out, changed := ReduceRaw(raw, config.Reduce{
		Enabled: true, Mode: "smart", Percent: 85,
		ThresholdTokens: 10, KeepSystem: true, KeepRecent: 1,
	})
	if !changed {
		t.Fatal("esperava reducao")
	}
	var m struct {
		Messages []struct {
			Content string `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(out, &m)
	all := ""
	for _, msg := range m.Messages {
		all += msg.Content + "\n"
	}
	if !strings.Contains(all, "ParseConfig") {
		t.Fatalf("termo raro deveria sobreviver a reducao agressiva; resultado: %q", all)
	}
}

func TestSmartPreservesProtected(t *testing.T) {
	old := strings.Repeat("antigo\n", 500)
	raw := body(t, []string{"sistema", old, "pergunta final"}, "")
	out, _ := ReduceRaw(raw, config.Reduce{
		Enabled: true, Mode: "smart", Percent: 90,
		ThresholdTokens: 10, KeepSystem: true, KeepRecent: 1,
	})
	var m struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if json.Unmarshal(out, &m) != nil || len(m.Messages) == 0 {
		t.Fatalf("json invalido ou vazio: %s", out)
	}
	if m.Messages[0].Role != "system" || m.Messages[0].Content != "sistema" {
		t.Fatal("system nao preservado intacto")
	}
	last := m.Messages[len(m.Messages)-1].Content
	if !strings.Contains(last, "pergunta final") {
		t.Fatalf("ultimo turno nao preservado: %q", last)
	}
}

func TestSmartDeterministic(t *testing.T) {
	lines := make([]string, 0, 40)
	for i := 0; i < 40; i++ {
		lines = append(lines, fmt.Sprintf("linha generica de contexto %d com palavras comuns", i))
	}
	raw := body(t, []string{"sistema", strings.Join(lines, "\n"), "pergunta"}, "")
	r := config.Reduce{Enabled: true, Mode: "smart", Percent: 70, ThresholdTokens: 10, KeepSystem: true, KeepRecent: 1}
	a, _ := ReduceRaw(raw, r)
	b, _ := ReduceRaw(raw, r)
	if string(a) != string(b) {
		t.Fatal("saida nao deterministica entre execucoes")
	}
}

func TestSmartShortUntouched(t *testing.T) {
	raw := body(t, []string{"sistema", "1+1?"}, "")
	out, changed := ReduceRaw(raw, config.Reduce{Enabled: true, Mode: "smart", Percent: 50, ThresholdTokens: 500})
	if changed {
		t.Fatalf("prompt curto nao deveria mudar: %s", out)
	}
}

func TestSmartRecencyReservesNewest(t *testing.T) {
	// 60 linhas de recheio (saliência parecida) + fato raro NO MEIO.
	// Com reserva de recência, o mais recente é protegido; o fato raro segue
	// vivo por saliência mesmo em corte profundo e keep_recent=0.
	lines := make([]string, 0, 61)
	for i := 0; i < 30; i++ {
		lines = append(lines, fmt.Sprintf("linha generica de contexto %d com palavras comuns", i))
	}
	lines = append(lines, "destaque: ParseConfig valida timeout_max")
	for i := 30; i < 60; i++ {
		lines = append(lines, fmt.Sprintf("linha generica de contexto %d com palavras comuns", i))
	}
	raw := body(t, []string{"sistema", strings.Join(lines, "\n"), "pergunta final"}, "")
	out, changed := ReduceRaw(raw, config.Reduce{
		Enabled: true, Mode: "smart", Percent: 85, Recency: 0.4,
		ThresholdTokens: 10, KeepSystem: true, KeepRecent: 0,
	})
	if !changed {
		t.Fatal("esperava reducao")
	}
	var m struct {
		Messages []struct {
			Content string `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(out, &m)
	all := ""
	for _, msg := range m.Messages {
		all += msg.Content + "\n"
	}
	if !strings.Contains(all, "ParseConfig") {
		t.Fatalf("fato raro deveria sobreviver (saliencia) mesmo em corte profundo: %q", all)
	}
	if !strings.Contains(all, "pergunta final") {
		t.Fatalf("instrucao mais recente deveria ser protegida pela recencia: %q", all)
	}
}

func TestSmartFailOpen(t *testing.T) {
	out, changed := ReduceRaw([]byte("nada json"), config.Reduce{Enabled: true, Mode: "smart", Percent: 50})
	if changed || string(out) != "nada json" {
		t.Fatal("fail-open quebrou com corpo invalido")
	}
}
