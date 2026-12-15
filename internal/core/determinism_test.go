package core

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"contextgraph/internal/config"
)

// Este arquivo cristaliza o INVARIANTE DE DETERMINISMO do ContextGraph:
// a mesma entrada + o mesmo config devvem sempre a mesma saída, byte a
// byte. É a garantia científica central do proxy (redução determinística,
// sem amostragem de LLM). Os testes abaixo rodam no `go test` comum
// (reprodutíveis, seed fixa) e há um alvo Fuzz para exploração não
// limitada (`go test -fuzz`).
//
// Além de determinismo, checamos as invariantes de safety:
//   - fail-open: corpo inválido -> devolvido intacto, changed=false;
//   - validade de tool refs: uma entrada VÁLIDA nunca gera saída com
//     tool_call/tool result pendurado (a redução pode limpar, nunca
//     inventar referência).

var fuzzConfigs = []config.Reduce{
	{Enabled: true, Mode: "smart", Percent: 20, ThresholdTokens: 10, KeepSystem: true, KeepRecent: 3, Recency: 0.6},
	{Enabled: true, Mode: "smart", Percent: 50, ThresholdTokens: 1, KeepSystem: true, KeepRecent: 1, Recency: 0.4},
	{Enabled: true, Mode: "smart", Percent: 95, ThresholdTokens: 1, KeepSystem: true, KeepRecent: 0, Recency: 0},
	{Enabled: true, Mode: "smart", Percent: 95, ThresholdTokens: 1, KeepSystem: false, KeepRecent: 0, Recency: 0.95},
	{Enabled: true, Mode: "trunc", Percent: 60, ThresholdTokens: 1, KeepSystem: true, KeepRecent: 1},
	{Enabled: true, Mode: "trunc", Percent: 95, ThresholdTokens: 1, KeepSystem: true, KeepRecent: 0},
	{Enabled: true, Mode: "trunc", Percent: 95, ThresholdTokens: 1, KeepSystem: false, KeepRecent: 0},
}

// randWords gera n palavras (escolha determinística pela seed do rng).
func randWords(rng *rand.Rand, n int) string {
	words := []string{"alfa", "bravo", "charlie", "delta", "texto", "contexto", "needle", "rare"}
	var b strings.Builder
	for i := 0; i < n; i++ {
		if i%30 == 0 && i > 0 {
			b.WriteString(" ")
		}
		b.WriteString(words[rng.Intn(len(words))])
	}
	return b.String()
}

// genValidBody gera um corpo de chat VÁLIDO (toda tool_call tem exatamenete
// um tool result correspondente) com tamanhos variados, determinístico pela
// seed. Serve à propriedade "entrada válida -> saída válida".
func genValidBody(seed int64) []byte {
	rng := rand.New(rand.NewSource(seed))
	nMsgs := 2 + rng.Intn(8)
	msgs := []map[string]any{{"role": "system", "content": "sistema de teste"}}
	for i := 0; i < nMsgs; i++ {
		switch rng.Intn(3) {
		case 0: // user simples
			msgs = append(msgs, map[string]any{"role": "user", "content": randWords(rng, 20+rng.Intn(400))})
		case 1: // user multipart
			msgs = append(msgs, map[string]any{"role": "user", "content": []any{
				map[string]any{"type": "text", "text": randWords(rng, 40+rng.Intn(300))},
			}})
		default: // par assistant(tool_calls) + tool(result) — sempre casado
			id := fmt.Sprintf("call_%d", i)
			msgs = append(msgs, map[string]any{
				"role":    "assistant",
				"content": "",
				"tool_calls": []any{map[string]any{
					"id":   id,
					"type": "function",
					"function": map[string]any{
						"name":      "fn",
						"arguments": randWords(rng, 40+rng.Intn(3000)),
					},
				}},
			})
			msgs = append(msgs, map[string]any{
				"role": "tool", "tool_call_id": id,
				"content": randWords(rng, 30+rng.Intn(2000)),
			})
		}
	}
	out, _ := json.Marshal(map[string]any{"model": "m", "messages": msgs})
	return out
}

// genBadBody gera um corpo com tool refs QUEBRADAS (órfãos) para provar que
// a redução é fail-safe: a saída nunca traz pendura.
func genBadBody(seed int64) []byte {
	rng := rand.New(rand.NewSource(seed))
	msgs := []map[string]any{
		{"role": "system", "content": "sistema"},
		{"role": "user", "content": randWords(rng, 200)},
		// call SEM result (órfão de call)
		{
			"role":    "assistant",
			"content": "",
			"tool_calls": []any{map[string]any{
				"id": "c1", "type": "function",
				"function": map[string]any{"name": "f", "arguments": randWords(rng, 500)},
			}},
		},
		// result SEM call (órfão de result)
		{"role": "tool", "tool_call_id": "ghost", "content": randWords(rng, 500)},
		{"role": "user", "content": "pergunta final"},
	}
	out, _ := json.Marshal(map[string]any{"model": "m", "messages": msgs})
	return out
}

// assertDeterministic exige byte-estabilidade entre duas execuções.
func assertDeterministic(t *testing.T, label string, raw []byte, cfgs ...config.Reduce) {
	t.Helper()
	for _, cfg := range cfgs {
		a, ca := ReduceRaw(raw, cfg)
		b, cb := ReduceRaw(raw, cfg)
		if string(a) != string(b) {
			t.Fatalf("[%s] não determinístico (cfg=%+v):\nA=%s\nB=%s", label, cfg, a, b)
		}
		if ca != cb {
			t.Fatalf("[%s] flag 'changed' não determinístico (cfg=%+v)", label, cfg)
		}
		// trunc via PruneBody direto (mesmo caminho, checagem explícita)
		if cfg.Mode == "trunc" {
			p1, c1 := PruneBody(raw, cfg)
			p2, c2 := PruneBody(raw, cfg)
			if string(p1) != string(p2) || c1 != c2 {
				t.Fatalf("[%s] PruneBody não determinístico (cfg=%+v)", label, cfg)
			}
		}
	}
}

// TestDeterminismoPropriedade: para muitos (seed x config), a saída é
// byte-estável E a validade de tool refs é preservada.
func TestDeterminismoPropriedade(t *testing.T) {
	for seed := int64(0); seed < 60; seed++ {
		valid := genValidBody(seed)
		assertDeterministic(t, fmt.Sprintf("valid#%d", seed), valid, fuzzConfigs...)

		// propriedade: entrada válida -> saída válida (só quando mudou)
		for _, cfg := range fuzzConfigs {
			out, changed := ReduceRaw(valid, cfg)
			if changed {
				toolRefsValid(t, out)
			}
		}
	}
}

// TestDeterminismoFailSafe: entrada com refs quebradas -> a redução é
// determinística e a saída nunca fica com pendura.
func TestDeterminismoFailSafeBadRefs(t *testing.T) {
	for seed := int64(0); seed < 30; seed++ {
		bad := genBadBody(seed)
		assertDeterministic(t, fmt.Sprintf("bad#%d", seed), bad, fuzzConfigs...)
		for _, cfg := range fuzzConfigs {
			out, changed := ReduceRaw(bad, cfg)
			if changed {
				toolRefsValid(t, out)
			}
		}
	}
}

// TestFailOpenCorposInvalidos: corpo não-JSON / não-chat devolvido intacto.
func TestFailOpenCorposInvalidos(t *testing.T) {
	bad := []string{"", "{", `{"messages":`, "texto puro", "{invalido", `[1,2]`, `{"messages":[]}`}
	for _, s := range bad {
		for _, mode := range []string{"smart", "trunc"} {
			cfg := config.Reduce{Enabled: true, Mode: mode, Percent: 95, ThresholdTokens: 1}
			out, changed := ReduceRaw([]byte(s), cfg)
			if changed {
				t.Fatalf("fail-open violado p/ %q (%s): changed=true", s, mode)
			}
			if string(out) != s {
				t.Fatalf("fail-open alterou corpo inválido %q -> %s", s, out)
			}
		}
	}
}

// toolRefsBroken devolve a lista de pendurices (vazia = válido). Versão pura,
// sem *testing.T, para uso no alvo Fuzz (que não expõe T).
func toolRefsBroken(body []byte) []string {
	var m struct {
		Messages []map[string]any `json:"messages"`
	}
	if json.Unmarshal(body, &m) != nil {
		return []string{"json inválido"}
	}
	calls := map[string]bool{}
	results := map[string]bool{}
	var bad []string
	for _, mm := range m.Messages {
		role, _ := mm["role"].(string)
		switch role {
		case "assistant":
			for _, id := range toolCallIDs(mm) {
				calls[id] = true
			}
		case "tool":
			if id := toolResultID(mm); id != "" {
				results[id] = true
			}
		}
	}
	for id := range calls {
		if !results[id] {
			bad = append(bad, "call sem result: "+id)
		}
	}
	for id := range results {
		if !calls[id] {
			bad = append(bad, "result sem call: "+id)
		}
	}
	return bad
}

// FuzzReduceDeterministic: exploração não limitada do invariante. Rode com
// `go test -run ^$ -fuzz FuzzReduceDeterministic ./internal/core/`.
// O callback aceita bytes arbitrários: valida fail-open, determinismo e
// (quando for um chat body válido) a integridade das tool refs.
func FuzzReduceDeterministic(f *testing.F) {
	f.Add([]byte(`{"messages":[{"role":"user","content":"oi"}]}`))
	f.Add([]byte("nada json"))
	f.Add([]byte(`{"messages":[{"role":"assistant","tool_calls":[{"id":"c1","function":{"arguments":"{}"}}]},{"role":"tool","tool_call_id":"c1","content":"x"}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, cfg := range fuzzConfigs {
			a, ca := ReduceRaw(data, cfg)
			b, cb := ReduceRaw(data, cfg)
			if string(a) != string(b) || ca != cb {
				t.Fatalf("determinismo violado (fuzz) cfg=%+v", cfg)
			}
			// fail-open: se não é um chat body, saída == entrada
			var probe struct {
				Messages []any `json:"messages"`
			}
			if json.Unmarshal(data, &probe) != nil || probe.Messages == nil {
				if string(a) != string(data) {
					t.Fatalf("fail-open violado: corpo não-chat foi alterado cfg=%+v", cfg)
				}
				continue
			}
			if ca {
				// chat body reduzido -> tool refs devem permanecer íntegras
				if bad := toolRefsBroken(a); len(bad) > 0 {
					t.Fatalf("tool refs penduradas: %v", bad)
				}
			}
		}
	})
}
