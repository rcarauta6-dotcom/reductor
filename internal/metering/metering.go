// Package metering mede tokens do contexto e decide quando comprimir:
// ContadorDeTokens (tiktoken para famílias OpenAI, heurística declarada
// para o restante) e PoliticaDeCompressao (gatilho % da janela + cauda
// verbatim). Implementa a spec token-metering (Parte 2).
package metering

import (
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	tiktoken "github.com/pkoukk/tiktoken-go"
)

// Mensagem é o envelope mínimo consumido pelo contador.
type Mensagem struct {
	Role    string
	Content string
}

// ContadorDeTokens é a porta de medição (RF-01/RF-02/RF-06).
type ContadorDeTokens interface {
	Medir(msgs []Mensagem, modelo string) int
}

// ContadorPadrao conta com tiktoken quando a família é conhecida e cai
// para uma heurística conservadora (runas/3) nos demais casos — nunca
// panica, nunca derruba o fluxo (EC-01/EC-05, RF-06).
type ContadorPadrao struct {
	mu    sync.Mutex
	cache map[string]*tiktoken.Tiktoken
}

// NovoContador cria o contador padrão.
func NovoContador() *ContadorPadrao {
	return &ContadorPadrao{cache: map[string]*tiktoken.Tiktoken{}}
}

// encodingPara resolve (com cache) o encoder tiktoken da família/modelo.
func (c *ContadorPadrao) encodingPara(modelo string) (*tiktoken.Tiktoken, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if enc, ok := c.cache[modelo]; ok {
		return enc, nil
	}
	enc, err := tiktoken.EncodingForModel(modelo)
	if err != nil {
		return nil, err
	}
	c.cache[modelo] = enc
	return enc, nil
}

// Medir devolve o total de tokens das mensagens (+ overhead por mensagem
// do formato chat: role delimiters ≈ 4 tokens/msg, como no cookbook OpenAI).
func (c *ContadorPadrao) Medir(msgs []Mensagem, modelo string) int {
	if len(msgs) == 0 {
		return 0
	}
	enc, err := c.encodingPara(strings.TrimSpace(modelo))
	total := 0
	for _, m := range msgs {
		total += 4 // overhead role/name por mensagem
		if err == nil && enc != nil {
			total += len(enc.EncodeOrdinary(m.Content))
		} else {
			total += estimativaLocal(m.Content)
		}
	}
	return total
}

// estimativaLocal é o tokenizador customizado/fallback para famílias sem
// tiktoken (modelos locais): runas/3 com piso 1 para texto não-vazio
// (heurística declarada e determinística — EC-05).
func estimativaLocal(texto string) int {
	n := utf8.RuneCountInString(texto)
	if n == 0 {
		return 0
	}
	est := (n + 2) / 3
	if est < 1 {
		return 1
	}
	return est
}

// EstimativaCharsQuatro preserva a régua histórica (chars/4) para
// comparação/compatibilidade de logs.
func EstimativaCharsQuatro(texto string) int {
	return utf8.RuneCountInString(texto) / 4
}

var _ ContadorDeTokens = (*ContadorPadrao)(nil)

// CategoriaProtegida marca elementos que nunca são cortados (RF-05).
type CategoriaProtegida string

const (
	CatSystem   CategoriaProtegida = "SYSTEM"
	CatTools    CategoriaProtegida = "TOOLS"
	CatAgentsMD CategoriaProtegida = "AGENTS_MD"
)

// PoliticaDeCompressao decide o gatilho e a cauda verbatim (RF-03/RF-04/RF-05).
type PoliticaDeCompressao struct {
	GatilhoPercentual int                  // % da janela (default 70)
	CaudaTurnos       int                  // turnos recentes verbatim (default 6)
	JanelaPorModelo   map[string]int       // max_tokens por modelo (RF-07)
	Protegidos        []CategoriaProtegida // default: SYSTEM, TOOLS, AGENTS_MD
}

// PoliticaPadrao devolve a política com os defaults da spec.
func PoliticaPadrao() PoliticaDeCompressao {
	return PoliticaDeCompressao{
		GatilhoPercentual: 70,
		CaudaTurnos:       6,
		JanelaPorModelo:   map[string]int{},
		Protegidos:        []CategoriaProtegida{CatSystem, CatTools, CatAgentsMD},
	}
}

// normalizada devolve consigo defaults quando campos estão zerados.
func (p PoliticaDeCompressao) normalizada() PoliticaDeCompressao {
	if p.GatilhoPercentual <= 0 {
		p.GatilhoPercentual = 70
	}
	if p.GatilhoPercentual > 100 {
		p.GatilhoPercentual = 100
	}
	if p.CaudaTurnos < 0 {
		p.CaudaTurnos = 0
	}
	if len(p.Protegidos) == 0 {
		p.Protegidos = PoliticaPadrao().Protegidos
	}
	if p.JanelaPorModelo == nil {
		p.JanelaPorModelo = map[string]int{}
	}
	return p
}

// Janela devolve a janela (max_tokens) do modelo, ou 0 se desconhecida.
func (p PoliticaDeCompressao) Janela(modelo string) int {
	return p.JanelaPorModelo[modelo]
}

// DeveComprimir indica se tokens atingiu o gatilho % da janela
// (inclusivo: dispara em >=, EC-04). Janela 0 nunca dispara.
func (p PoliticaDeCompressao) DeveComprimir(tokens, janela int) bool {
	if janela <= 0 {
		return false
	}
	pol := p.normalizada()
	limiar := janela * pol.GatilhoPercentual / 100
	return tokens >= limiar
}

// DeveComprimirModelo usa a janela configurada por modelo.
func (p PoliticaDeCompressao) DeveComprimirModelo(tokens int, modelo string) bool {
	janela := p.JanelaPorModelo[modelo]
	if janela <= 0 {
		janela = JanelaPadrao(modelo)
	}
	return p.DeveComprimir(tokens, janela)
}

// JanelaPadrao devolve janelas usuais conhecidas por família.
func JanelaPadrao(modelo string) int {
	m := strings.ToLower(modelo)
	switch {
	case strings.HasPrefix(m, "gpt-4o"), strings.HasPrefix(m, "o1"), strings.HasPrefix(m, "o3"), strings.HasPrefix(m, "o4"):
		return 128000
	case strings.HasPrefix(m, "gpt-4"):
		return 128000
	case strings.HasPrefix(m, "gpt-3.5"):
		return 16385
	case strings.Contains(m, "claude"):
		return 200000
	case strings.Contains(m, "llama"), strings.Contains(m, "qwen"), strings.Contains(m, "ollama"):
		return 32768
	}
	return 0
}

// Protegida indica se a categoria está na lista de proteção da política.
func (p PoliticaDeCompressao) Protegida(cat CategoriaProtegida) bool {
	for _, c := range p.normalizada().Protegidos {
		if c == cat {
			return true
		}
	}
	return false
}

// Validar confere a política (faixas seguras).
func (p PoliticaDeCompressao) Validar() error {
	pol := p.normalizada()
	if pol.GatilhoPercentual <= 0 || pol.GatilhoPercentual > 100 {
		return fmt.Errorf("metering: gatilho_percentual fora de 1..100: %d", p.GatilhoPercentual)
	}
	for modelo, janela := range pol.JanelaPorModelo {
		if janela < 0 {
			return fmt.Errorf("metering: janela negativa p/ %q: %d", modelo, janela)
		}
	}
	return nil
}
