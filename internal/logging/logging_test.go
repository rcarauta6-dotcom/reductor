package logging

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"
)

// newBufLogger monta um logger JSON apontando para um buffer (para inspecionar
// o que Emit escreve, sem tocar no os.Stderr real).
func newBufLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewJSONHandler(&buf, nil)), &buf
}

// TestEmitCamposOpcionais garante que Emit inclui só os campos presentes — a
// regra dura do logger é "evento estruturado, nunca conteúdo".
func TestEmitCamposOpcionais(t *testing.T) {
	// Caso mínimo: só provider/status/streaming/duração; nada de opcionais.
	l, buf := newBufLogger()
	Emit(l, RequestEvent{Provider: "openai", Status: 200, Streaming: false, Started: time.Now()})
	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("saída não é JSON válido: %v\n%s", err, buf.String())
	}
	for _, k := range []string{"provider", "status", "streaming", "duration_ms"} {
		if _, ok := got[k]; !ok {
			t.Errorf("campo obrigatório %q ausente", k)
		}
	}
	for _, k := range []string{"model", "task", "build", "error", "fail_open", "prompt_tokens", "total_tokens"} {
		if _, ok := got[k]; ok {
			t.Errorf("campo opcional %q deveria estar ausente", k)
		}
	}

	// Caso completo: todos os opcionais presentes.
	buf.Reset()
	Emit(l, RequestEvent{
		Provider: "anthropic", Status: 500, Streaming: true,
		Started: time.Now(), Model: "claude", Task: "reduza", Build: "v1",
		Err: "boom", FailOpen: true, PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15,
	})
	got = map[string]any{}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("saída não é JSON válido: %v", err)
	}
	for _, k := range []string{"model", "task", "build", "error", "fail_open", "prompt_tokens", "completion_tokens", "total_tokens"} {
		if _, ok := got[k]; !ok {
			t.Errorf("campo opcional %q deveria estar presente", k)
		}
	}
	if got["fail_open"] != true {
		t.Errorf("fail_open deveria ser true")
	}
}

// withStderr redireciona os.Stderr para um pipe durante fn e devolve o que foi
// escrito (o handler do slog captura os.Stderr no momento em que o logger é
// construído, então a troca precisa acontecer antes de New).
func withStderr(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stderr = w
	fn() // escreve em w (os.Stderr redirecionado)
	w.Close() // fecha o write side -> EOF no read side
	out, _ := io.ReadAll(r)
	r.Close()
	os.Stderr = old
	return string(out)
}

// TestNewNiveis confere o mapeamento de nível: em "error"/"warn" um Info não
// sai; em "info"/"debug"/default sai.
func TestNewNiveis(t *testing.T) {
	check := func(level string, expectInfo bool) {
		t.Helper()
		out := withStderr(t, func() {
			l := New(level)
			if l == nil {
				t.Fatalf("New(%q) retornou nil", level)
			}
			Emit(l, RequestEvent{Provider: "x", Status: 200, Started: time.Now()})
		})
		if expectInfo && out == "" {
			t.Errorf("level %q deveria emitir o Info, mas nada foi escrito", level)
		}
		if !expectInfo && out != "" {
			t.Errorf("level %q deveria filtrar o Info, mas saiu: %s", level, out)
		}
	}
	check("error", false)
	check("warn", false)
	check("info", true)
	check("debug", true)
	check("", true) // default
}
