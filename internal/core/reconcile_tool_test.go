package core

import (
	"encoding/json"
	"strings"
	"testing"

	"contextgraph/internal/config"
)

// toolBody monta um body com uma troca de ferramenta:
// system, user, assistant(tool_calls + arguments), tool(result), user(final).
func toolBody(t *testing.T, args string, result string) []byte {
	t.Helper()
	msgs := []map[string]any{
		{"role": "system", "content": "sistema"},
		{"role": "user", "content": "use a ferramenta para ler o arquivo"},
		{
			"role":    "assistant",
			"content": "",
			"tool_calls": []any{
				map[string]any{
					"id":   "call_1",
					"type": "function",
					"function": map[string]any{
						"name":      "read_file",
						"arguments": args,
					},
				},
			},
		},
		{"role": "tool", "tool_call_id": "call_1", "content": result},
		{"role": "user", "content": "resuma o que a ferramenta retornou"},
	}
	body := map[string]any{"model": "agnes-2.5-flash", "messages": msgs}
	out, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return out
}

func bigArgs() string {
	return `{"data":"` + strings.Repeat("x", 3000) + `"}`
}

// resultMuitasLinhas devolve um resultado longo: 60 linhas genéricas + 1 rara.
func resultMuitasLinhas() string {
	var b strings.Builder
	for i := 0; i < 60; i++ {
		b.WriteString("linha generica de saida da ferramenta numero ")
		b.WriteString(strings.Repeat("g", 40))
		b.WriteString("\n")
	}
	b.WriteString("marcador: o arquivo contem a senha secreta S3CR37\n")
	return b.String()
}

// toolRefsValid falha se ha tool_call sem result ou result sem call.
func toolRefsValid(t *testing.T, body []byte) {
	t.Helper()
	var m struct {
		Messages []map[string]any `json:"messages"`
	}
	if json.Unmarshal(body, &m) != nil {
		t.Fatalf("json invalido apos reducao: %s", body)
	}
	calls := map[string]bool{}
	results := map[string]bool{}
	for _, mm := range m.Messages {
		role, _ := mm["role"].(string)
		switch role {
		case "assistant":
			for _, id := range toolCallIDs(mm) {
				calls[id] = true
			}
		case "tool":
			results[toolResultID(mm)] = true
		}
	}
	for id := range calls {
		if !results[id] {
			t.Errorf("tool_call pendurado (sem result): %s", id)
		}
	}
	for id := range results {
		if !calls[id] {
			t.Errorf("tool result pendurado (sem call): %s", id)
		}
	}
}

func msgIndexByRole(body []byte, role string) []map[string]any {
	var m struct {
		Messages []map[string]any `json:"messages"`
	}
	_ = json.Unmarshal(body, &m)
	var out []map[string]any
	for _, mm := range m.Messages {
		if r, _ := mm["role"].(string); r == role {
			out = append(out, mm)
		}
	}
	return out
}

// A1: o resultado de tool (reducível) é cortado; arguments (estrutura) intactos.
func TestSmartReducesToolResultKeepsArgs(t *testing.T) {
	raw := toolBody(t, bigArgs(), resultMuitasLinhas())
	out, changed := ReduceRaw(raw, config.Reduce{
		Enabled: true, Mode: "smart", Percent: 60,
		ThresholdTokens: 10, KeepSystem: true, KeepRecent: 1, Recency: 0.2,
	})
	if !changed {
		t.Fatal("esperava reducao do resultado de tool")
	}
	toolRefsValid(t, out)

	// arguments preservados (estrutura da chamada)
	ass := msgIndexByRole(out, "assistant")
	if len(ass) == 0 {
		t.Fatal("assistant com tool_calls sumiu")
	}
	tcs := ass[0]["tool_calls"].([]any)
	fn := tcs[0].(map[string]any)["function"].(map[string]any)
	if strings.Count(fn["arguments"].(string), "x") < 3000 {
		t.Fatalf("arguments deveriam estar intactos (estrutura preservada)")
	}

	// resultado cortado: marcador no fim provavelmente saiu, texto ficou menor
	tools := msgIndexByRole(out, "tool")
	if len(tools) > 0 {
		after := tools[0]["content"].(string)
		if len([]rune(after)) >= len([]rune(resultMuitasLinhas())) {
			t.Fatalf("resultado de tool nao foi reduzido")
		}
	}
}

// A1 invariante: se o resultado cai inteiro, o tool_call cai junto (sem pendurar).
func TestSmartDropsPairTogetherWhenResultPruned(t *testing.T) {
	raw := toolBody(t, bigArgs(), "resultado minusculo")
	out, _ := ReduceRaw(raw, config.Reduce{
		Enabled: true, Mode: "smart", Percent: 95,
		ThresholdTokens: 1, KeepSystem: true, KeepRecent: 0, Recency: 0,
	})
	toolRefsValid(t, out)

	tools := msgIndexByRole(out, "tool")
	ass := msgIndexByRole(out, "assistant")
	anyCall := false
	for _, a := range ass {
		if len(toolCallIDs(a)) > 0 {
			anyCall = true
		}
	}
	// invariante: call e result presentes JUNTOS ou ausentes JUNTOS
	if anyCall != (len(tools) > 0) {
		t.Fatalf("invariante violada: call=%v result=%d (deveriam ir juntos)", anyCall, len(tools))
	}
}

// A1 em modo trunc tambem reconcilia referencias de tool.
func TestTruncReconcilesToolRefs(t *testing.T) {
	raw := toolBody(t, bigArgs(), "resultado minusculo")
	out, _ := PruneBody(raw, config.Reduce{
		Enabled: true, Percent: 95, ThresholdTokens: 1,
		KeepSystem: true, KeepRecent: 0,
	})
	toolRefsValid(t, out)
}

// A1: par de tool protegido (keep_recent) permanece inteiro, call+result+args.
func TestSmartKeepsProtectedToolPair(t *testing.T) {
	raw := toolBody(t, bigArgs(), resultMuitasLinhas())
	out, _ := ReduceRaw(raw, config.Reduce{
		Enabled: true, Mode: "smart", Percent: 60,
		ThresholdTokens: 10, KeepSystem: true, KeepRecent: 4, Recency: 0.4,
	})
	toolRefsValid(t, out)

	tools := msgIndexByRole(out, "tool")
	if len(tools) == 0 {
		t.Fatal("result de tool protegido nao deveria sumir")
	}
	if !strings.Contains(tools[0]["content"].(string), "S3CR37") {
		t.Fatalf("resultado protegido deveria ficar intacto; got %q", tools[0]["content"])
	}
	ass := msgIndexByRole(out, "assistant")
	anyCall := false
	for _, a := range ass {
		anyCall = anyCall || len(toolCallIDs(a)) > 0
	}
	if !anyCall {
		t.Fatal("tool_call do par protegido sumiu mas o result ficou (pendurado)")
	}
}

// A1: sem tool_refs, comportamento antigo permanece idêntico (regressão).
func TestNoToolCallsUnchangedBehavior(t *testing.T) {
	old := strings.Repeat("antigo\n", 500)
	raw := body(t, []string{"sistema", old, "pergunta final"}, "")
	out, changed := ReduceRaw(raw, config.Reduce{
		Enabled: true, Mode: "smart", Percent: 90,
		ThresholdTokens: 10, KeepSystem: true, KeepRecent: 1,
	})
	_ = out
	if !changed {
		t.Fatal("esperava reducao no caso sem tool (regressao)")
	}
}
