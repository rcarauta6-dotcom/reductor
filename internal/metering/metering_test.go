package metering

import (
	"strings"
	"testing"
)

func TestMedirVazioECdeterminismo(t *testing.T) {
	c := NovoContador()
	if got := c.Medir(nil, "gpt-4o"); got != 0 {
		t.Errorf("vazio = %d", got)
	}
	msgs := []Mensagem{{Role: "user", Content: "ola mundo"}}
	a := c.Medir(msgs, "gpt-4o-mini")
	b := c.Medir(msgs, "gpt-4o-mini")
	if a != b || a <= 4 {
		t.Errorf("determinismo = %d/%d (quer igual e > overhead)", a, b)
	}
	// overhead por mensagem: 2 msgs > 1 msg com mesmo texto
	duas := []Mensagem{{Role: "user", Content: "ola"}, {Role: "assistant", Content: "ola"}}
	uma := []Mensagem{{Role: "user", Content: "ola"}}
	if c.Medir(duas, "gpt-4o") <= 2*c.Medir(uma, "gpt-4o") {
		// não precisa ser estritamente maior-de-dobro; só distinto e crescente
		if !(c.Medir(duas, "gpt-4o") > c.Medir(uma, "gpt-4o")) {
			t.Error("mais mensagens deveria contar mais")
		}
	}
}

func TestMedirFamilias(t *testing.T) {
	c := NovoContador()
	msgs := []Mensagem{{Role: "user", Content: "The quick brown fox jumps over the lazy dog."}}
	// famílias tiktoken conhecidas: contagem positiva e estável
	for _, modelo := range []string{"gpt-4o", "gpt-4o-mini", "gpt-4", "gpt-3.5-turbo"} {
		v := c.Medir(msgs, modelo)
		if v <= 4 {
			t.Errorf("%s = %d (esperava tokens reais + overhead)", modelo, v)
		}
	}
	// família desconhecida/local: fallback sem panic (EC-01/EC-05)
	v := c.Medir(msgs, "modelo-local-xyz")
	if v <= 4 {
		t.Errorf("fallback local = %d", v)
	}
	// modelo vazio: fallback
	if v := c.Medir(msgs, ""); v <= 4 {
		t.Errorf("modelo vazio = %d", v)
	}
	// espaços em volta do nome não quebram o cache/resolução
	if v := c.Medir(msgs, "  gpt-4o  "); v <= 4 {
		t.Errorf("modelo com espaços = %d", v)
	}
}

func TestEstimativas(t *testing.T) {
	if estimativaLocal("") != 0 {
		t.Error("vazio deveria ser 0")
	}
	if estimativaLocal("a") != 1 {
		t.Error("1 runa deveria ser >=1")
	}
	if estimativaLocal(strings.Repeat("x", 300)) != 100 {
		t.Error("300 runas /3 = 100")
	}
	if EstimativaCharsQuatro("12345678") != 2 {
		t.Error("chars/4 = 2")
	}
}

func TestPoliticaGatilho(t *testing.T) {
	p := PoliticaPadrao()
	janela := 1000 // 70% = 700
	cases := []struct {
		tokens int
		want   bool
	}{
		{0, false}, {699, false}, {700, true}, {701, true}, {1000, true}, {2000, true},
	}
	for _, tc := range cases {
		if got := p.DeveComprimir(tc.tokens, janela); got != tc.want {
			t.Errorf("tokens=%d janela=%d: got %v quer %v", tc.tokens, janela, got, tc.want)
		}
	}
	// janela 0 nunca dispara (EC-03)
	if p.DeveComprimir(10_000_000, 0) {
		t.Error("janela 0 disparou")
	}
	// política zero usa defaults (70%)
	var zero PoliticaDeCompressao
	if !zero.DeveComprimir(700, 1000) || zero.DeveComprimir(699, 1000) {
		t.Error("defaults zerados incorretos")
	}
}

func TestPoliticaPorModeloEJanelas(t *testing.T) {
	p := PoliticaPadrao()
	p.JanelaPorModelo = map[string]int{"meu-modelo": 1000}
	if !p.DeveComprimirModelo(700, "meu-modelo") || p.DeveComprimirModelo(699, "meu-modelo") {
		t.Error("janela por modelo ignorada")
	}
	if p.Janela("meu-modelo") != 1000 || p.Janela("outro") != 0 {
		t.Error("Janela() incorreta")
	}
	// modelo conhecido sem config usa JanelaPadrao
	if !p.DeveComprimirModelo(200000, "claude-sonnet") {
		t.Error("claude 200k em 100% deveria disparar")
	}
	if p.DeveComprimirModelo(10, "gpt-4o") {
		t.Error("gpt-4o com 10 tokens não deveria disparar")
	}
	for modelo, wantPos := range map[string]bool{
		"gpt-4o": true, "gpt-4": true, "gpt-3.5-turbo": true,
		"claude-3-opus": true, "llama3": true, "qwen2": true, "desconhecido": false,
	} {
		if got := JanelaPadrao(modelo) > 0; got != wantPos {
			t.Errorf("JanelaPadrao(%q)>0 = %v quer %v", modelo, got, wantPos)
		}
	}
}

func TestPoliticaProtegidosEValidacao(t *testing.T) {
	p := PoliticaPadrao()
	for _, cat := range []CategoriaProtegida{CatSystem, CatTools, CatAgentsMD} {
		if !p.Protegida(cat) {
			t.Errorf("default deveria proteger %s", cat)
		}
	}
	custom := PoliticaDeCompressao{Protegidos: []CategoriaProtegida{CatSystem}}
	if custom.Protegida(CatTools) {
		t.Error("customizada não deveria proteger TOOLS")
	}
	if err := p.Validar(); err != nil {
		t.Errorf("padrão inválido: %v", err)
	}
	bad := PoliticaPadrao()
	bad.JanelaPorModelo = map[string]int{"x": -1}
	if err := bad.Validar(); err == nil {
		t.Error("janela negativa deveria rejeitar")
	}
	// gatilho >100 é clampado pela normalização do DeveComprimir; Validar
	// aceita via normalizada (100) — documenta comportamento.
	big := PoliticaDeCompressao{GatilhoPercentual: 150}
	if err := big.Validar(); err != nil {
		t.Errorf("gatilho 150 deveria normalizar p/ 100: %v", err)
	}
	if !big.DeveComprimir(1000, 1000) || big.DeveComprimir(999, 1000) {
		t.Error("clamp 100 incorreto")
	}
}
