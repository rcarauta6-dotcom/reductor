package core

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"contextgraph/internal/config"
)

// A4: corte em fronteira de palavra (truncateWord) + guarda de saliência no
// fato de topo.

func TestTruncateWord(t *testing.T) {
	cases := []struct {
		s    string
		n    int
		want string
	}{
		{"", 5, ""},
		{"abc", 0, ""},
		{"abc", 10, "abc"},
		{"ola mundo feliz", 9, "ola mundo"}, // fronteira exata
		{"ola mundo feliz", 10, "ola mundo"}, // cai no meio de "feliz" -> recua
		{"ola mundo feliz", 7, "ola"},        // cai no meio de "mundo" -> recua
		{"aa bb cc dd ee 0", 10, "aa bb cc"}, // "d" parcial é descartado
		{"abcdefghij", 5, "abcde"},           // token único: corte bruto
		{"a b c", 1, "a"},
		{"a b c", 2, "a"},
		{"x y", 2, "x"},
	}
	for i, c := range cases {
		if got := truncateWord(c.s, c.n); got != c.want {
			t.Fatalf("case %d: truncateWord(%q, %d) = %q, quer %q", i, c.s, c.n, got, c.want)
		}
	}
}

// O fato de topo não é truncado se restaria menos da metade: é descartado
// inteiro e unidades menores enchem o orçamento.
func TestSmartGuardDescartaTopoTruncado(t *testing.T) {
	var big strings.Builder
	for i := 0; i < 40; i++ {
		if i > 0 {
			big.WriteString(" ")
		}
		fmt.Fprintf(&big, "zzzalfa%d", i)
	}
	old := big.String() + "\n" + strings.Repeat("linha de contexto generica\n", 5)
	raw := body(t, []string{"sistema", old, "pergunta final"}, "")
	r := config.Reduce{Enabled: true, Mode: "smart", Percent: 90, ThresholdTokens: 10, KeepSystem: true, KeepRecent: 1}
	out, changed := ReduceRaw(raw, r)
	if !changed {
		t.Fatal("esperava reducao")
	}
	a, _ := ReduceRaw(raw, r)
	if string(out) != string(a) {
		t.Fatal("saida nao deterministica")
	}
	var m struct {
		Messages []struct {
			Content string `json:"content"`
		} `json:"messages"`
	}
	if json.Unmarshal(out, &m) != nil {
		t.Fatalf("json invalido: %s", out)
	}
	all := ""
	for _, msg := range m.Messages {
		all += msg.Content + "\n"
	}
	if strings.Contains(all, "zzzalfa") {
		t.Fatalf("fato de topo deveria ser descartado inteiro (meio-fato e' pior): %q", all)
	}
	if !strings.Contains(all, "linha") {
		t.Fatalf("unidades menores deveriam encher o orcamento: %q", all)
	}
}

// Invariante do modo smart: todo fragmento truncado e' prefixo de fronteira
// de palavra de uma linha original (nunca meio-palavra).
func TestSmartCorteEmFronteira(t *testing.T) {
	lines := make([]string, 0, 40)
	for i := 0; i < 40; i++ {
		lines = append(lines, fmt.Sprintf("palavra de contexto numero %03d", i))
	}
	raw := body(t, []string{"sistema", strings.Join(lines, "\n"), "pergunta"}, "")
	r := config.Reduce{Enabled: true, Mode: "smart", Percent: 70, ThresholdTokens: 10, KeepSystem: true, KeepRecent: 0, Recency: 0}
	out, changed := ReduceRaw(raw, r)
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
	whole := map[string]bool{}
	for _, ln := range lines {
		whole[ln] = true
	}
	for _, msg := range m.Messages {
		c := msg.Content
		if c == "sistema" || c == "pergunta" {
			continue
		}
		for _, frag := range strings.Split(c, "\n") {
			if frag == "" || whole[frag] {
				continue
			}
			ok := false
			for _, ln := range lines {
				lr, fr := []rune(ln), []rune(frag)
				if len(fr) < len(lr) && strings.HasPrefix(ln, frag) && fr[len(fr)-1] != ' ' && lr[len(fr)] == ' ' {
					ok = true
					break
				}
			}
			if !ok {
				t.Fatalf("fragmento nao termina em fronteira de palavra: %q", frag)
			}
		}
	}
}

// Invariante do modo trunc: a mensagem truncada e' um prefixo do conteudo
// original e termina em fronteira de palavra (o proximo rune do original e'
// espaco), nunca no meio de um token.
func TestPruneCorteEmFronteira(t *testing.T) {
	old := strings.Repeat("aaaa bbbb cccc dddd ", 100)
	raw := body(t, []string{"sistema", old, "pergunta atual"}, "")
	out, changed := PruneBody(raw, config.Reduce{Enabled: true, Percent: 60, ThresholdTokens: 10, KeepSystem: true, KeepRecent: 1})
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
	found := false
	for _, msg := range m.Messages {
		c := msg.Content
		if c == "sistema" || c == "pergunta atual" || c == "" {
			continue
		}
		found = true
		if !strings.HasPrefix(old, c) {
			t.Fatalf("conteudo nao e prefixo do original: ...%q", tail24(c))
		}
		if len(c) < len(old) && old[len(c)] != ' ' {
			t.Fatalf("corte no meio do token: ...%q", tail24(c))
		}
	}
	if !found {
		t.Fatal("nenhuma mensagem truncada encontrada")
	}
}

func tail24(s string) string {
	if len(s) <= 24 {
		return s
	}
	return s[len(s)-24:]
}
