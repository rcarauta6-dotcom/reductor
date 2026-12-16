package core

import (
	"encoding/json"
	"strings"
	"testing"

	"contextgraph/internal/config"
)

func TestContentMassTipos(t *testing.T) {
	if contentMass("abcd") != 4 {
		t.Error("string")
	}
	if got := contentMass([]any{"ab", map[string]any{"text": "cde"}, map[string]any{"outro": 1}, 42}); got != 5 {
		t.Errorf("multipart = %d (quer 2+3)", got)
	}
	// default: json.Marshal
	if got := contentMass(123); got != 3 {
		t.Errorf("número = %d", got)
	}
	if got := contentMass(nil); got != 4 { // "null"
		t.Errorf("nil = %d", got)
	}
}

func TestTruncateWordFronteiras(t *testing.T) {
	cases := []struct {
		name string
		s    string
		n    int
		want string
	}{
		{"n<=0", "abc", 0, ""},
		{"cabe", "abc", 10, "abc"},
		{"exato", "abc def", 3, "abc"},
		{"recua p/ espaco", "abc def ghi", 6, "abc"},
		{"token unico", "abcdefghij", 4, "abcd"},
	}
	for _, tc := range cases {
		if got := truncateWord(tc.s, tc.n); got != tc.want {
			t.Errorf("%s: got %q quer %q", tc.name, got, tc.want)
		}
	}
}

func TestTruncateContentTipos(t *testing.T) {
	// string
	if got := truncateContent("abcdefgh", 3); got != "abc" {
		t.Errorf("string = %v", got)
	}
	// multipart que estoura na 2ª parte
	parts := []any{
		map[string]any{"type": "text", "text": "ab"},
		map[string]any{"type": "text", "text": "cdefgh"},
		map[string]any{"type": "text", "text": "ignorado"},
	}
	out, ok := truncateContent(parts, 4).([]any)
	if !ok || len(out) != 2 {
		t.Fatalf("multipart = %v", out)
	}
	// parte não-mapa passa direto; budget 0 quebra de imediato
	mixed := []any{"solto", map[string]any{"text": "ab"}}
	if got := truncateContent(mixed, 1); got == nil {
		t.Error("mixed nil")
	}
	if got := truncateContent([]any{map[string]any{"text": "ab"}}, 0); got == nil {
		t.Error("budget 0 nil")
	}
	// tipo inesperado devolve intacto
	if got := truncateContent(42, 1); got != 42 {
		t.Errorf("default = %v", got)
	}
}

func TestMessageMassComTools(t *testing.T) {
	mm := map[string]any{
		"content": "abcd",
		"tool_calls": []any{
			map[string]any{"function": map[string]any{"arguments": "xyz"}},
			"lixo",
			map[string]any{"sem": "function"},
			map[string]any{"function": map[string]any{"arguments": 42}},
		},
	}
	// 4 + 3 (só a 1ª válida conta)
	if got := messageMass(mm); got != 7 {
		t.Errorf("messageMass = %d (quer 7)", got)
	}
	if got := messageMass(map[string]any{"content": "ab"}); got != 2 {
		t.Errorf("sem tools = %d", got)
	}
}

func TestToolCallIDsEResultID(t *testing.T) {
	mm := map[string]any{"tool_calls": []any{
		map[string]any{"id": "c1"},
		map[string]any{"id": ""},
		"lixo",
		map[string]any{"id": "c2"},
		map[string]any{"semid": 1},
	}}
	if ids := toolCallIDs(mm); len(ids) != 2 || ids[0] != "c1" || ids[1] != "c2" {
		t.Errorf("ids = %v", ids)
	}
	if ids := toolCallIDs(map[string]any{}); ids != nil {
		t.Errorf("sem tool_calls = %v (quer nil)", ids)
	}
	if got := toolResultID(map[string]any{"tool_call_id": "r1"}); got != "r1" {
		t.Errorf("resultID = %q", got)
	}
	if got := toolResultID(map[string]any{}); got != "" {
		t.Errorf("sem id = %q", got)
	}
}

func TestReconcileToolRefsRamos(t *testing.T) {
	msgs := []any{
		"nao-mapa",
		map[string]any{"role": "system", "content": "sys"},
		// assistant com par válido (call+result)
		map[string]any{"role": "assistant", "content": "", "tool_calls": []any{
			map[string]any{"id": "ok", "type": "function"},
			map[string]any{"id": "orfa", "type": "function"},
		}},
		map[string]any{"role": "tool", "tool_call_id": "ok", "content": "resultado"},
		map[string]any{"role": "tool", "tool_call_id": "sumido", "content": "x"},
		map[string]any{"role": "tool", "content": "sem id"},
		// assistant vazio sem tools -> cai fora
		map[string]any{"role": "assistant", "content": "   "},
		// assistant com content -> fica
		map[string]any{"role": "assistant", "content": "texto final"},
		// assistant com calls órfãs mas sem content -> cai fora
		map[string]any{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{"id": "morto"}}},
	}
	out := reconcileToolRefs(msgs)
	text := mustJSON(t, out)
	for _, banned := range []string{`"orfa"`, `"sumido"`, `"morto"`} {
		if strings.Contains(text, banned) {
			t.Errorf("referência pendurada %s sobreviveu:\n%s", banned, text)
		}
	}
	for _, kept := range []string{`"ok"`, `"sys"`, `"texto final"`} {
		if !strings.Contains(text, kept) {
			t.Errorf("esperava %s preservado:\n%s", kept, text)
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPruneBodyFailOpen(t *testing.T) {
	r := config.Reduce{Enabled: true, Percent: 50, ThresholdTokens: 0, KeepSystem: true, KeepRecent: 1}
	if _, changed := PruneBody([]byte(`{quebrado`), r); changed {
		t.Error("json inválido deveria ser fail-open (false)")
	}
	if _, changed := PruneBody([]byte(`{"model":"m"}`), r); changed {
		t.Error("sem messages deveria ser fail-open")
	}
	if _, changed := PruneBody([]byte(`{"messages":[]}`), r); changed {
		t.Error("messages vazio deveria ser fail-open")
	}
	if _, changed := PruneBody([]byte(`{"messages":["lixo"]}`), r); changed {
		t.Error("mensagem não-mapa deveria ser fail-open")
	}
	off := config.Reduce{Enabled: false}
	if _, changed := PruneBody([]byte(`{"messages":[{"role":"user","content":"x"}]}`), off); changed {
		t.Error("desligado deveria ser false")
	}
}

func TestPruneBodyTruncaEDescarta(t *testing.T) {
	long := strings.Repeat("palavra ", 100)
	body := `{"model":"m","messages":[` +
		`{"role":"system","content":"sys"},` +
		`{"role":"user","content":"` + long + `"},` +
		`{"role":"assistant","content":"` + long + `"},` +
		`{"role":"user","content":"atual"}` +
		`]}`
	r := config.Reduce{Enabled: true, Percent: 90, ThresholdTokens: 0, KeepSystem: true, KeepRecent: 1}
	out, changed := PruneBody([]byte(body), r)
	if !changed {
		t.Fatal("esperava redução")
	}
	var m map[string]any
	_ = json.Unmarshal(out, &m)
	msgs := m["messages"].([]any)
	if len(msgs) == 0 {
		t.Fatal("nenhuma mensagem restou")
	}
	first := msgs[0].(map[string]any)
	if first["role"] != "system" || first["content"] != "sys" {
		t.Errorf("system deveria ser intocado: %v", first)
	}
	last := msgs[len(msgs)-1].(map[string]any)
	if last["content"] != "atual" {
		t.Errorf("último turno deveria ficar verbatim: %v", last)
	}
	if m["model"] != "m" {
		t.Errorf("model deveria ser preservado: %v", m["model"])
	}
}

func TestReduceRawRoteamento(t *testing.T) {
	raw := []byte(`{"model":"m","messages":[{"role":"user","content":"oi"}]}`)
	// desligado -> intacto
	if out, changed := ReduceRaw(raw, config.Reduce{Enabled: false}); changed || string(out) != string(raw) {
		t.Errorf("desligado = %v %s", changed, out)
	}
	// trunc -> PruneBody (fail-open p/ json inválido)
	if _, changed := ReduceRaw([]byte(`{x`), config.Reduce{Enabled: true, Mode: "trunc"}); changed {
		t.Error("trunc inválido deveria ser fail-open")
	}
	// smart (default) -> fail-open p/ json inválido
	if _, changed := ReduceRaw([]byte(`{x`), config.Reduce{Enabled: true, Mode: "smart"}); changed {
		t.Error("smart inválido deveria ser fail-open")
	}
	// mensagens não-mapa no smart -> fail-open
	if _, changed := ReduceRaw([]byte(`{"messages":["lixo"]}`), config.Reduce{Enabled: true, Mode: "smart"}); changed {
		t.Error("smart com lixo deveria ser fail-open")
	}
}

func TestSplitUnitsESentences(t *testing.T) {
	// linhas curtas
	if got := splitUnits("a\nb\n\n c "); len(got) != 3 {
		t.Errorf("linhas = %v", got)
	}
	// linha longa com frases (caminho de splitSentences)
	long := strings.Repeat("Frase um. Frase dois aqui. ", 30)
	units := splitUnits(long)
	if len(units) < 2 {
		t.Errorf("frases = %d unidades", len(units))
	}
	// splitSentences direto: várias formas de fronteira
	for _, s := range []string{"Oi. Tudo bem?", "Sem ponto final", "a! B? C. d", ""} {
		_ = splitSentences(s)
	}
	if got := splitSentences("Um. Dois."); len(got) != 2 {
		t.Errorf("sentences = %v", got)
	}
}

func TestSmartReduceCasosLimite(t *testing.T) {
	r := config.Reduce{Enabled: true, Mode: "smart", Percent: 95, ThresholdTokens: 0, KeepSystem: true, KeepRecent: 0, Recency: 2.0}
	// Recency >0.95 é clampada internamente (não panica)
	raw := []byte(`{"messages":[{"role":"user","content":"` + strings.Repeat("alfa beta gama ", 50) + `"}]}`)
	if _, err := json.Marshal(raw); err != nil {
		t.Fatal(err)
	}
	out, _ := smartReduce(raw, r)
	if len(out) == 0 {
		t.Error("smartReduce devolveu vazio")
	}
	// mensagem não-mapa -> fail-open
	if _, changed := smartReduce([]byte(`{"messages":[42]}`), r); changed {
		t.Error("não-mapa deveria ser fail-open")
	}
	// sem messages -> fail-open
	if _, changed := smartReduce([]byte(`{"model":"m"}`), r); changed {
		t.Error("sem messages deveria ser fail-open")
	}
}
