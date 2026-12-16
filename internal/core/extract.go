package core

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"contextgraph/internal/graph"
)

// ExtratorDeNos extrai nós do histórico antigo (antes do corte) para o
// grafo: decisões, erros, comandos e arquivos mencionados. Determinístico,
// sem LLM — o motor de sumarização por LLM seria uma camada posterior
// (spec NG-01: decidir quais nós criar é do pipeline, não do grafo).
type ExtratorDeNos struct {
	// MaxPorTipo limita nós por tipo por extração (evita inundar o grafo).
	MaxPorTipo int
	// MaxTextoRunas trunca o payload textual de cada nó.
	MaxTextoRunas int
}

// ExtratorPadrao devolve o extrator com limites seguros.
func ExtratorPadrao() ExtratorDeNos {
	return ExtratorDeNos{MaxPorTipo: 20, MaxTextoRunas: 280}
}

var (
	reCaminhoArquivo = regexp.MustCompile(`\b[\w./-]+\.(?:go|py|js|ts|tsx|jsx|md|json|yaml|yml|toml|sh|sql)\b`)
	// comando precedido por início de linha, "$ " ou ": " (logs e prosa).
	reComandoShell = regexp.MustCompile(`(?:^|\n|\$\s+|:\s+)((?:go|make|npm|yarn|pnpm|python3?|pytest|docker|kubectl|git|curl|bash|sh)\s+[^\n]{1,120})`)
	reErro         = regexp.MustCompile(`(?i)\b(error|erro|falha|exception|panic|traceback|failed|failure)\b`)
	reDecisao      = regexp.MustCompile(`(?i)\b(decidi|decidimos|decisão|decisao|escolhi|usaremos|vamos usar|adotamos|optamos|definimos)\b`)
)

// Extrair varre msgsAny[0:corte] e devolve os nós candidatos (sem inserir).
func (e ExtratorDeNos) Extrair(msgsAny []any, corte int, sessaoID string) []graph.No {
	if corte <= 0 || sessaoID == "" {
		return nil
	}
	if corte > len(msgsAny) {
		corte = len(msgsAny)
	}
	maxTipo := e.MaxPorTipo
	if maxTipo <= 0 {
		maxTipo = 20
	}
	maxTexto := e.MaxTextoRunas
	if maxTexto <= 0 {
		maxTexto = 280
	}
	contagem := map[graph.TipoNo]int{}
	vistos := map[string]bool{} // dedup por (tipo, payload) normalizado
	var out []graph.No

	add := func(tipo graph.TipoNo, payload string) {
		if contagem[tipo] >= maxTipo {
			return
		}
		payload = strings.TrimSpace(payload)
		if payload == "" {
			return
		}
		key := string(tipo) + "|" + strings.ToLower(payload)
		if vistos[key] {
			return
		}
		vistos[key] = true
		contagem[tipo]++
		campo := campoDoTipo(tipo)
		b, _ := json.Marshal(map[string]string{campo: truncarRunas(payload, maxTexto)})
		out = append(out, graph.No{
			SessaoID:  sessaoID,
			Tipo:      tipo,
			Payload:   string(b),
			Lifecycle: graph.Active,
		})
	}

	for i := 0; i < corte; i++ {
		mm, ok := msgsAny[i].(map[string]any)
		if !ok {
			continue
		}
		role := roleDe(msgsAny[i])
		texto := strings.TrimSpace(contentText(mm["content"]))
		if texto == "" {
			continue
		}
		// Decisão: marcadores fortes em qualquer turno.
		if m := reDecisao.FindString(texto); m != "" {
			add(graph.Decisao, trechoAoRedor(texto, m, maxTexto))
		}
		// Erro: assistente/tool reportando falha.
		if role == "assistant" || role == "tool" {
			if m := reErro.FindString(texto); m != "" {
				add(graph.Erro, trechoAoRedor(texto, m, maxTexto))
			}
		}
		// Comando: linhas de shell no turno.
		for _, m := range reComandoShell.FindAllStringSubmatch(texto, -1) {
			if len(m) > 1 {
				add(graph.Comando, m[1])
			}
		}
		// Arquivo: caminhos com extensão mencionados.
		for _, caminho := range reCaminhoArquivo.FindAllString(texto, -1) {
			add(graph.Arquivo, caminho)
		}
	}
	return out
}

// ExtrairEInserir extrai e persiste os nós; devolve quantos inseriu.
func (e ExtratorDeNos) ExtrairEInserir(msgsAny []any, corte int, sessaoID string, repo graph.RepositorioDeGrafo) (int, error) {
	if repo == nil {
		return 0, fmt.Errorf("extract: repositório nil")
	}
	nos := e.Extrair(msgsAny, corte, sessaoID)
	n := 0
	for _, no := range nos {
		if err := repo.InserirNo(no); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func campoDoTipo(tipo graph.TipoNo) string {
	switch tipo {
	case graph.Decisao:
		return "texto"
	case graph.Objetivo:
		return "objetivo"
	case graph.Arquivo:
		return "caminho"
	case graph.Erro:
		return "mensagem"
	case graph.Comando:
		return "comando"
	case graph.TrechoDeCodigo:
		return "trecho"
	}
	return "texto"
}

// trechoAoRedor devolve até maxRunas ao redor da primeira ocorrência do marcador.
func trechoAoRedor(texto, marcador string, maxRunas int) string {
	idx := strings.Index(strings.ToLower(texto), strings.ToLower(marcador))
	if idx < 0 {
		return truncarRunas(texto, maxRunas)
	}
	inicio := idx - 40
	if inicio < 0 {
		inicio = 0
	}
	fim := idx + len(marcador) + 120
	if fim > len(texto) {
		fim = len(texto)
	}
	return truncarRunas(texto[inicio:fim], maxRunas)
}

func truncarRunas(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max]) + "…"
}
