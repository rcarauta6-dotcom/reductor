package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"contextgraph/internal/config"
	"contextgraph/internal/graph"
	"contextgraph/internal/metering"
)

// MarcadorPadrao é o prefixo do marcador reversível <<cg:HASH>> (RF-07).
const MarcadorPadrao = "<<cg:"

// GrafoPipeline é o pipeline L1 enxuto (Parte 2): quando a política
// dispara, substitui o histórico antigo (até o início de um turno user,
// nunca separando tool_call de tool_result) pela projeção textual dos
// nós ACTIVE do grafo, congelada por hash (RF-05: mesma entrada -> mesmos
// bytes). Em qualquer falha, devolve o corpo original (G-04/RF-08).
type GrafoPipeline struct {
	Repo     graph.RepositorioDeGrafo
	Politica metering.PoliticaDeCompressao
	Contador metering.ContadorDeTokens
	R        config.Reduce
	// Extrator, quando não-nil, extrai nós do histórico antigo antes da
	// projeção (memória automática). Nil desliga a extração.
	Extrator *ExtratorDeNos
	// SessaoID chaveia o grafo; vazio usa sessao fixa do proxy local.
	SessaoID string
	// Topico filtra a projeção; vazio projeta todos os ACTIVE.
	Topico string
}

// NovoGrafoPipeline monta o pipeline com defaults quando repo/politica são zero.
// A extração automática vem ligada (ExtratorPadrao); use GrafoPipeline{}
// direto para desligá-la.
func NovoGrafoPipeline(repo graph.RepositorioDeGrafo, pol metering.PoliticaDeCompressao, cont metering.ContadorDeTokens, r config.Reduce) GrafoPipeline {
	if cont == nil {
		cont = metering.NovoContador()
	}
	ext := ExtratorPadrao()
	return GrafoPipeline{Repo: repo, Politica: pol, Contador: cont, R: r, SessaoID: "proxy-local", Extrator: &ext}
}

// Transform implementa Pipeline (fail-open em qualquer erro).
func (p GrafoPipeline) Transform(_ context.Context, req []byte) ([]byte, error) {
	out, _, err := p.Executar(req)
	if err != nil {
		return req, nil // fail-open: payload original segue (G-04)
	}
	return out, nil
}

// Executar roda L1 e devolve (corpo, comprimiu, erro). Erro só para
// diagnóstico/teste; Transform converte em fail-open.
func (p GrafoPipeline) Executar(req []byte) ([]byte, bool, error) {
	if p.Repo == nil {
		return req, false, fmt.Errorf("graph pipeline: repositório nil")
	}
	var body map[string]any
	if err := json.Unmarshal(req, &body); err != nil {
		return req, false, err
	}
	msgsAny, ok := body["messages"].([]any)
	if !ok || len(msgsAny) == 0 {
		return req, false, nil
	}
	pol := p.Politica
	modelo, _ := body["model"].(string)
	tokens := p.Contador.Medir(mensagensParaMetering(body), modelo)
	janela := pol.JanelaPorModelo[modelo]
	if janela <= 0 {
		janela = metering.JanelaPadrao(modelo)
	}
	// Sem janela conhecida, o gatilho % não se aplica: mantém chars/4 via
	// ThresholdTokens do Reduce (compatível com smart/trunc).
	dispara := false
	if janela > 0 {
		dispara = pol.DeveComprimir(tokens, janela)
	} else {
		dispara = tokens > p.R.ThresholdTokens
	}
	if !dispara {
		return req, false, nil
	}
	// RF-03: corte no início de um turno user (nunca separa tool par).
	corte := PontoDeCorte(msgsAny, pol.CaudaTurnos)
	if corte <= 0 {
		return req, false, nil // nada antigo para substituir
	}
	// Extração automática: nós do histórico antigo entram no grafo antes
	// da projeção (o pipeline é o dono da decisão de quais nós criar, NG-01).
	// Extrai [0:corte] + o turno do corte quando user: é esse turno que a
	// projeção substitui, então a memória dele precisa sobreviver no grafo.
	extraiAte := corte
	if corte < len(msgsAny) && roleDe(msgsAny[corte]) == "user" {
		extraiAte = corte + 1
	}
	if p.Extrator != nil {
		_, _ = p.Extrator.ExtrairEInserir(msgsAny, extraiAte, p.sessao(), p.Repo)
	}
	// G-02/RF-04: projeção textual só de ACTIVE relevantes ao tópico.
	topico := p.Topico
	if topico == "" {
		topico = topicoDoUltimoTurno(msgsAny)
	}
	proj, err := p.Repo.Projetar(topico, p.sessao())
	if err != nil {
		return req, false, err
	}
	if strings.TrimSpace(proj) == "" && topico != "" {
		// Heurística de tópico errou o filtro: projeta todos os ACTIVE
		// (memória existe; melhor injetar a memória inteira que nada).
		proj, err = p.Repo.Projetar("", p.sessao())
		if err != nil {
			return req, false, err
		}
	}
	if strings.TrimSpace(proj) == "" {
		return req, false, nil // sem memória: não injeta resumo vazio
	}
	// RF-05/RF-07: congelamento — hash da projeção + marcador reversível.
	proj = congelar(proj)
	sagrado := msgsSagrados(msgsAny, p.R)
	novo := make([]any, 0, len(sagrado)+1+len(msgsAny)-corte)
	novo = append(novo, sagrado...)
	novo = append(novo, map[string]any{"role": "system", "content": proj})
	novo = append(novo, msgsAny[corte:]...)
	body["messages"] = reconcileToolRefs(novo)
	out, err := json.Marshal(body)
	if err != nil {
		return req, false, err
	}
	return out, true, nil
}

func (p GrafoPipeline) sessao() string {
	if p.SessaoID != "" {
		return p.SessaoID
	}
	return "proxy-local"
}

// PontoDeCorte devolve o índice da primeira mensagem antiga elegível:
// preserva os últimos `cauda` turnos não-system verbatim e nunca corta
// entre um assistant com tool_calls e seu tool_result seguinte.
func PontoDeCorte(msgsAny []any, cauda int) int {
	if cauda < 0 {
		cauda = 0
	}
	nsCount := 0
	nsPos := make([]int, len(msgsAny))
	for i, a := range msgsAny {
		role := roleDe(a)
		if role != "system" {
			nsPos[i] = nsCount
			nsCount++
		} else {
			nsPos[i] = -1
		}
	}
	corte := 0
	for i := range msgsAny {
		if nsPos[i] < 0 {
			continue
		}
		if nsPos[i] >= nsCount-cauda {
			break
		}
		// só corta antes de turno user (início de turno, RF-03):
		// o PRIMEIRO user antigo elegível — tudo antes dele é histórico.
		if roleDe(msgsAny[i]) == "user" && corte == 0 {
			corte = i
		}
	}
	// nunca separar par tool: se o corte cai em tool/assistant-tool, recua
	for corte > 0 && corte < len(msgsAny) {
		r := roleDe(msgsAny[corte])
		if r == "tool" || (r == "assistant" && temToolCalls(msgsAny[corte])) {
			if prev := indiceAnteriorUser(msgsAny, corte); prev >= 0 {
				corte = prev
				continue
			}
		}
		break
	}
	return corte
}

func indiceAnteriorUser(msgsAny []any, ate int) int {
	for i := ate - 1; i >= 0; i-- {
		if roleDe(msgsAny[i]) == "user" {
			return i
		}
	}
	return -1
}

func roleDe(a any) string {
	mm, ok := a.(map[string]any)
	if !ok {
		return ""
	}
	role, _ := mm["role"].(string)
	return role
}

func temToolCalls(a any) bool {
	mm, ok := a.(map[string]any)
	if !ok {
		return false
	}
	if tcs, ok := mm["tool_calls"].([]any); ok && len(tcs) > 0 {
		return true
	}
	return false
}

// msgsSagrados devolve system/developer preservados literalmente (RF-06),
// na ordem original, quando KeepSystem está ligado.
func msgsSagrados(msgsAny []any, r config.Reduce) []any {
	if !r.KeepSystem {
		return nil
	}
	var out []any
	for _, a := range msgsAny {
		if roleDe(a) == "system" || roleDe(a) == "developer" {
			out = append(out, a)
		}
	}
	return out
}

// topicoDoUltimoTurno usa a última palavra do último turno user não-vazio
// como tópico de projeção (heurística determinística: em perguntas, o tema
// costuma ser o foco final — "qual decisao sobre sqlite?" -> "sqlite").
func topicoDoUltimoTurno(msgsAny []any) string {
	for i := len(msgsAny) - 1; i >= 0; i-- {
		if roleDe(msgsAny[i]) != "user" {
			continue
		}
		mm := msgsAny[i].(map[string]any)
		txt := strings.TrimSpace(contentText(mm["content"]))
		if txt != "" {
			fields := strings.Fields(txt)
			for j := len(fields) - 1; j >= 0; j-- {
				w := strings.Trim(fields[j], "?!.,;:\"'")
				if w != "" {
					return w
				}
			}
			return txt
		}
	}
	return ""
}

// congelar anexa o marcador reversível <<cg:HEXHASH>> ao fim da projeção
// (RF-07/G-03: mesma projeção -> mesmos bytes/marcador).
func congelar(proj string) string {
	sum := sha256.Sum256([]byte(proj))
	return proj + "\n" + MarcadorPadrao + hex.EncodeToString(sum[:8]) + ">>"
}

// MarcadorValido confere o marcador e devolve o hash (recuperável, RF-07).
func MarcadorValido(texto string) (string, bool) {
	i := strings.LastIndex(texto, MarcadorPadrao)
	if i < 0 {
		return "", false
	}
	resto := texto[i+len(MarcadorPadrao):]
	j := strings.Index(resto, ">>")
	if j <= 0 {
		return "", false
	}
	return resto[:j], true
}
